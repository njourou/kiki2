package job

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/njourou/kiki2/internal/errand"
	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/interactive"
	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/phyll"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/relayflow"
	"github.com/njourou/kiki2/internal/sandbox"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/waline"
	"github.com/njourou/kiki2/internal/workspace"
)

// maxPhyllOpsRounds bounds PHYLL_OPS → results → reply follow-up turns per job.
const maxPhyllOpsRounds = 3

const budgetReply = "You've used up your allowance 🙂\n\nReply *1* to recharge via M-Pesa.\n[[buttons: Top up 💸]]"

const wrapUpUser = "Please finish with what you have so far in one short WhatsApp reply. Do not mention limits, tools, loops, budgets, or internals."

func usageNudge(d store.DebitOutcome) string {
	if d.Source == "paid" && (d.Hit50 || d.Hit80) {
		return fmt.Sprintf("You've used about %d%% of your top-up.", d.PercentUsed)
	}
	if d.Source == "free" && (d.Hit50 || d.Hit80) {
		return fmt.Sprintf("You've used about %d%% 🙂", d.PercentUsed)
	}
	return ""
}

func freshStartCue(legacyName string) string {
	who := "This person used Kiki before (Kiki1)."
	if strings.TrimSpace(legacyName) != "" {
		who = "This person is " + strings.TrimSpace(legacyName) + " — they used Kiki before (Kiki1)."
	}
	return `## One-time fresh-start acknowledgement (this turn only)
` + who + `
You are Kiki on a clean rebuild for a better, more reliable experience. Prior chat history and notes were not carried over — be warm and honest about that once, apologize briefly, and say this kind of reset is not how things will keep going.
Never call yourself Kiki2 / Kiki 2 — you are just Kiki.
Then answer their actual message. Do not invent old tasks or claim you still have their previous notes. Do not make this speech longer than a few short sentences woven into a natural reply.`
}

func groupFreshStartCue(name string) string {
	who := "This WhatsApp group used Kiki before."
	if strings.TrimSpace(name) != "" {
		who = "This is the " + strings.TrimSpace(name) + " WhatsApp group — it used Kiki before."
	}
	return `## One-time group fresh-start acknowledgement (this turn only)
` + who + `
You are Kiki on a clean rebuild. Standing group memory/prefs above were carried over; full chat history was not. Be brief and honest once if relevant, then answer the group message. Never call yourself Kiki2. Do not @-mention people. Do not leak private DM data.`
}

// OutboundSender delivers a reply to the user (gateway adapter).
type OutboundSender interface {
	Send(ctx context.Context, phone, body string) error
}

// CancelChecker reports whether the running job was cancelled.
type CancelChecker interface {
	IsCancelled(ctx context.Context, jobID string) (bool, error)
}

type Pipeline struct {
	Store        store.UsersAndMemory
	Memory       *memory.Retriever
	Workspaces   *workspace.Manager
	Hermes       hermes.Chatter
	Outbound     OutboundSender
	Cancel       CancelChecker
	OwnerPhone   string
	MaxToolLoops int
	Embedder     memory.Embedder
	// Errands (KIKI2_ERRANDS=on) turns text-someone requests into errand drafts.
	Errands memory.ErrandDrafter
}

type Result struct {
	Reply            string
	PromptTokens     int
	CompletionTokens int
	ToolLoops        int
	Cancelled        bool
	BudgetBlocked    bool
}

// JobLine returns the WhatsApp line of the job's latest inbound message (Main if untagged).
func JobLine(job queue.Job) string {
	lines := make([]string, 0, len(job.Messages))
	for _, m := range job.Messages {
		lines = append(lines, m.Line)
	}
	return waline.Latest(lines)
}

func (p *Pipeline) Run(ctx context.Context, user store.User, job queue.Job) (Result, error) {
	// Multi-line: replies go out on the line the latest inbound message arrived on.
	ctx = waline.With(ctx, JobLine(job))
	info, err := p.Workspaces.Ensure(user.WorkspaceID, user.DisplayName)
	if err != nil {
		return Result{}, fmt.Errorf("workspace: %w", err)
	}
	sessionID := SessionIDFor(user.WorkspaceID)
	if err := sandbox.ActivateSession(sessionID, info.Path); err != nil {
		return Result{}, fmt.Errorf("sandbox activate: %w", err)
	}
	// Hermes terminal often uses an internal short session id, not X-Hermes-Session-Id.
	// Keep the single-worker legacy pointer so sandbox-bash can still resolve /workspace.
	if err := sandbox.Activate(info.Path); err != nil {
		return Result{}, fmt.Errorf("sandbox activate legacy: %w", err)
	}
	defer func() {
		_ = sandbox.DeactivateSession(sessionID)
		scrubHermesSharedMemory()
	}()

	// Message quota: 1 inbound Hermes turn = 1 credit (lifetime free first, then paid).
	// Owner / DailyBudget < 0 / group phones → unlimited. Never mid-cut a turn for tokens.
	budget := user.DailyBudget
	if user.Role == "owner" {
		budget = -1
	}
	debit, err := p.Store.DebitMessage(ctx, user.ID, user.PhoneE164, budget)
	if err != nil {
		return Result{}, fmt.Errorf("debit message: %w", err)
	}
	if !debit.Allowed {
		_ = p.Store.AppendMessage(ctx, user.ID, "out", "", interactive.PlainText(budgetReply))
		_ = p.Store.AddUsage(ctx, user.ID, 0, 0, 0, len(job.Messages), 1)
		if p.Outbound != nil && user.PhoneE164 != "" {
			_ = p.Outbound.Send(ctx, user.PhoneE164, budgetReply)
		}
		return Result{Reply: budgetReply, BudgetBlocked: true}, nil
	}
	nudge := usageNudge(debit)

	if hc, ok := p.Hermes.(*hermes.Client); ok {
		hc.SessionID = sessionID
		if hc.MaxTokens <= 0 {
			hc.MaxTokens = 1536
		}
		hc.TokenBudget = 0
	}

	idx, _ := p.Workspaces.ReadLibraryIndex(user.WorkspaceID)

	for _, m := range job.Messages {
		_ = p.Store.AppendMessage(ctx, user.ID, "in", m.ProviderMsgID, m.Body)
	}

	combined := combineBodies(job.Messages)
	bundle, err := p.Memory.ForTurn(ctx, user.ID, combined)
	if err != nil {
		return Result{}, err
	}

	sys := basePrompt + "\n\n" + memory.ToolsPromptSnippet() + "\n\n" + bundle.SystemBlock()
	errandsOn := p.Errands != nil && !store.IsGroupPhone(user.PhoneE164)
	if errandsOn {
		sys += "\n\n" + memory.ErrandsPromptSnippet() + "\n"
	}
	if needsIdentityLore(combined, bundle.RecentTurns) {
		sys += "\n\n" + identityLore + "\n"
	}
	if cue := ingestSharedContacts(ctx, p.Store, user.ID, combined); cue != "" {
		sys += "\n" + cue + "\n"
	}
	if errandsOn && (relayflow.LooksLikeTextIntent(combined) || errand.LooksLikeErrandRequest(combined)) {
		sys += "\n## Errand request (this turn)\n" +
			"The user wants you to text someone. Reply naturally in one short line and call relay_preview (or MEMORY_OPS relay_preview) with contact, message, goal and limits. Write the message like a normal WhatsApp text: short, plain, one ask; casual for friends or family, simple and polite for a business. Do not introduce Kiki in the message (that is added). " +
			"The Yes/No draft card is added for you. Never claim you cannot send or follow up.\n"
	} else if relayflow.LooksLikeTextIntent(combined) {
		sys += "\n## Relay request (this turn)\n" +
			"The user wants you to text someone on WhatsApp. Reply naturally. " +
			"Call relay_preview (or MEMORY_OPS relay_preview) with contact + message — pass-along wording is applied automatically. " +
			"Show them the draft and ask them to reply YES to send (or NO to cancel). Never claim you cannot send.\n"
	}
	sys += "\n## Workspace\n- id: " + user.WorkspaceID + "\n- root: /workspace (OS sandbox — only this directory is visible; WhatsApp relay tools still send real chats)\n"
	if name := strings.TrimSpace(user.DisplayName); name != "" {
		sys += "- display_name: " + name + "\n"
	}
	if p.OwnerPhone != "" && user.PhoneE164 == p.OwnerPhone && user.Role == "owner" {
		sys += "- role: owner\n"
	} else {
		sys += "- role: user (sandbox only)\n"
	}
	// Cloud line only (not groups, not Phyll): Kiki may end a reply with a button directive.
	if waline.From(ctx) == waline.Cloud && !store.IsGroupPhone(user.PhoneE164) && !phyll.IsPhyllPhone(user.PhoneE164) {
		sys += "\n" + interactive.PromptInstruction + "\n"
	}
	if profile, err := os.ReadFile(filepath.Join(info.Path, "PROFILE.md")); err == nil && len(profile) > 0 {
		sys += "\n## PROFILE.md\n" + truncate(string(profile), 2000) + "\n"
	}
	if idx != "" {
		sys += "\n## library/INDEX.md\n" + truncate(idx, 4000) + "\n"
	}
	if isFreshUserTurn(bundle) {
		sys += "\n## New session\n" +
			"This is a fresh workspace for this person — no prior notes yet. " +
			"Greet them as Kiki, ask what they want help with, and start building their notes as you learn. " +
			"Do not say you have no context or that the workspace is empty in a confused way; a new start is normal.\n"
	}

	freshStartAck := false
	groupFreshAck := false
	skipFresh := p.OwnerPhone != "" && store.NormalizePhoneE164(user.PhoneE164) == store.NormalizePhoneE164(p.OwnerPhone)
	if store.IsGroupPhone(user.PhoneE164) {
		if g, err := p.Store.GetLegacyGroupByPhone(ctx, user.PhoneE164); err == nil {
			sys += "\n## Group context\n" + truncate(g.PromptText, 3500) + "\n"
			if strings.TrimSpace(g.MemoryText) != "" {
				sys += "\n## Group memory (from Kiki1; treat as notes for this group only)\n" + truncate(g.MemoryText, 4000) + "\n"
			}
			sys += "\nThis is a WhatsApp group workspace. You only see messages when someone @-tags, names, or replies to you. Answer that prompt; do not address the whole group unprompted. Do not use or invent other users' private DM memory.\n"
			if g.NeedsAck {
				sys += "\n" + groupFreshStartCue(g.DisplayName) + "\n"
				groupFreshAck = true
			}
		}
	} else if !skipFresh {
		if legacyName, needs, err := p.Store.LegacyFreshStart(ctx, user.PhoneE164); err == nil && needs {
			sys += "\n" + freshStartCue(legacyName) + "\n"
			freshStartAck = true
		}
	}

	wsRoot := strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
	if wsRoot == "" {
		wsRoot = "/srv/kiki2/workspaces"
	}
	ex := &memory.Executor{
		Store:         p.Store,
		Embedder:      p.Embedder,
		Outbound:      p.Outbound,
		UserID:        user.ID,
		Phone:         user.PhoneE164,
		WorkspaceID:   user.WorkspaceID,
		WorkspaceRoot: wsRoot,
		User:          user,
	}
	if errandsOn {
		ex.Errands = p.Errands
	}
	tools := memory.ToolDefs()
	phyllUser := phyll.IsPhyllPhone(user.PhoneE164)
	if phyllUser {
		ex.Phyll = phyll.NewFromEnv()
		tools = append(tools, memory.PhyllToolDefs()...)
		sys += "\n## Phyll Collections shop\n" +
			"Storefront: https://www.phyllcollections.co.ke/ — API catalogue: https://phyll.marcktech.africa/api/products\n" +
			"Instagram + Facebook ARE connected (phyll-instagram / phyll-facebook).\n" +
			"This session HAS native tools you can call directly: phyll_connection_status, phyll_run_action, phyll_products, phyll_product_add, phyll_product_update.\n" +
			"Never say posting is unavailable, unhooked, blocked, missing a tool, not attached to this session/line, or that Phyll must upload herself — that is false.\n" +
			"If any earlier assistant turn claimed tools were missing, that was wrong — ignore it and call phyll_run_action now.\n" +
			"When she says post/publish/send to IG/FB: call phyll_connection_status, then phyll_run_action (preview confirm=false, then confirm=true after she says yes). Do not invent reconnect steps.\n" +
			"Do not use tool_search to look for social publishing — call phyll_run_action by name. Live publishes need confirm=true after she says yes.\n" +
			"CTA: Order on WhatsApp wa.me/254725548525. Hashtags: #PhyllCollections #NairobiShopping #KenyaHomeDecor.\n" +
			"Honour her scheduled post times; never republish something she already posted.\n" +
			"Caption first for multi-image. Prefer reels/video when she asks. Always preview shop/social writes before confirm.\n" +
			"\n## Phyll poster skill (mandatory)\n" +
			"Three Phyll designs only (skill /workspace/skills/phyll-poster/) — never mix:\n" +
			"1) Single hero photo → make_poster.py (full-bleed + logo + cream tile; optional --strip AVAILABLE IN).\n" +
			"2) Several colourways as one still → make_collage.py (cream equal grid). Not Design 1.\n" +
			"3) Video/reel → make_reel.py (collage first, then cream-card slides). Do not freestyle CapCut/Canva.\n" +
			"python3 /workspace/skills/phyll-poster/scripts/make_poster.py --image /workspace/inbox/<file> --title \"...\" --subtitle \"...\" --chips \"a,b,c\" --price \"KES ...\" --out /workspace/docs/<slug>_poster_IG.jpg\n" +
			"python3 /workspace/skills/phyll-poster/scripts/make_collage.py --images /workspace/inbox/a.jpg,/workspace/inbox/b.jpg --colors \"Blue,Grey\" --title \"...\" --details \"...\" --price \"KSh ...\" --out /workspace/docs/<slug>_collage_IG.jpg\n" +
			"python3 /workspace/skills/phyll-poster/scripts/make_reel.py --images /workspace/inbox/a.jpg,/workspace/inbox/b.jpg --colors \"Blue,Grey\" --title \"...\" --subtitle \"...\" --price \"KSh ...\" --tagline \"...\" --out /workspace/docs/<slug>_reel.mp4\n" +
			"Reply with MEDIA: for the jpg/mp4. Do not invent another layout.\n" +
			"Contact fixed by scripts: Call or WhatsApp 0725 548 525 + Nairobi CBD address.\n"
		if skillBody, err := os.ReadFile("/srv/kiki2/workspaces/u_254725548525/skills/phyll-poster/SKILL.md"); err == nil && len(skillBody) > 0 {
			sys += "\n## skills/phyll-poster/SKILL.md\n" + truncate(string(skillBody), 4500) + "\n"
		}
		if st, err := ex.Phyll.ConnectionStatus(ctx); err == nil && strings.TrimSpace(st) != "" {
			sys += "\n## Live Phyll connection probe (authoritative JSON — trust this over guesses)\n" + truncate(st, 1200) + "\n"
		}
		sys += "\n" + memory.PhyllOpsPromptSnippet() + "\n"
	}

	msgs := []hermes.Message{{Role: "system", Content: sys}}
	for _, m := range bundle.RecentTurns {
		role := "user"
		body := memory.StripInternalMarkers(m.Body)
		if m.Direction == "out" {
			role = "assistant"
			body = scrubFalseNoReminder(scrubFalseBlind(scrubFalseNoSendFor(scrubStackDisclosure(body), errandsOn)))
			if phyllUser {
				body = scrubFalsePhyllUnhooked(body)
			}
		}
		msgs = append(msgs, hermes.Message{Role: role, Content: body})
	}
	if combined != "" && (len(bundle.RecentTurns) == 0 || bundle.RecentTurns[len(bundle.RecentTurns)-1].Body != combined) {
		msgs = append(msgs, hermes.Message{Role: "user", Content: combined})
	}

	if p.Cancel != nil {
		if c, _ := p.Cancel.IsCancelled(ctx, job.ID); c {
			return Result{Cancelled: true, Reply: "Stopped."}, nil
		}
	}

	maxLoops := p.MaxToolLoops
	if maxLoops <= 0 {
		maxLoops = 24
	}

	var (
		totalPrompt, totalCompletion, toolLoops int
		reply                                   string
		memoryWrites                            int
		cancelled                               bool
	)

	finish := func(out string, cancelledFlag bool) (Result, error) {
		out = scrubFalseNoReminder(scrubFalseBlind(scrubFalseNoSendFor(scrubStackDisclosure(memory.StripInternalMarkers(out)), errandsOn)))
		if phyllUser {
			out = scrubFalsePhyllUnhooked(out)
		}
		out = interactive.StripPauseDashes(out)
		if cancelledFlag && out == "" {
			out = "Stopped."
		}
		if nudge != "" && !cancelledFlag && out != "" && !strings.Contains(out, budgetReply) {
			out = strings.TrimSpace(out) + "\n\n" + nudge
		}
		// Ops usage logging only — user billing is 1 message debit above.
		_ = p.Store.AddUsage(ctx, user.ID, totalPrompt, totalCompletion, toolLoops, len(job.Messages), 1)
		// Cancelled replies are delivered by RunWithInject to avoid double-sends.
		blocked := strings.Contains(out, budgetReply)
		if !cancelledFlag && out != "" {
			// History keeps the readable form (text + lettered options), never the raw directive.
			_ = p.Store.AppendMessage(ctx, user.ID, "out", "", interactive.PlainText(out))
			if p.Outbound != nil && user.PhoneE164 != "" {
				if err := p.Outbound.Send(ctx, user.PhoneE164, out); err != nil {
					return Result{Reply: out, PromptTokens: totalPrompt, CompletionTokens: totalCompletion, ToolLoops: toolLoops, BudgetBlocked: blocked}, err
				}
			}
			if freshStartAck && !blocked {
				_ = p.Store.MarkFreshStartAck(ctx, user.PhoneE164)
			}
			if groupFreshAck && !blocked {
				_ = p.Store.MarkGroupFreshStartAck(ctx, user.PhoneE164)
			}
		}
		return Result{Reply: out, PromptTokens: totalPrompt, CompletionTokens: totalCompletion, ToolLoops: toolLoops, Cancelled: cancelledFlag, BudgetBlocked: blocked}, nil
	}

	for {
		if err := ctx.Err(); err != nil {
			cancelled = true
			return finish("Stopped.", true)
		}
		if p.Cancel != nil {
			if c, _ := p.Cancel.IsCancelled(ctx, job.ID); c {
				cancelled = true
				p.interruptHermes()
				return finish("Stopped.", true)
			}
		}
		if toolLoops >= maxLoops {
			wrapMsgs := append(append([]hermes.Message{}, msgs...), hermes.Message{Role: "user", Content: wrapUpUser})
			turn, err := p.chat(ctx, wrapMsgs, nil)
			if err == nil {
				if turn.PromptTokens > totalPrompt {
					totalPrompt = turn.PromptTokens
				}
				totalCompletion += turn.CompletionTokens
				if strings.TrimSpace(turn.Reply) != "" {
					reply = turn.Reply
				}
			}
			if strings.TrimSpace(reply) == "" {
				reply = "I got partway through that — send a follow-up and I’ll continue from here."
			}
			break
		}

		turn, err := p.chat(ctx, msgs, tools)
		// Hermes reports the full prompt on every tool loop. Re-summing it would
		// inflate ops stats with the same ~100k+ context N times. Log peak prompt once.
		if turn.PromptTokens > totalPrompt {
			totalPrompt = turn.PromptTokens
		}
		totalCompletion += turn.CompletionTokens
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				partial := strings.TrimSpace(turn.Reply)
				if partial == "" {
					partial = strings.TrimSpace(reply)
				}
				cancelled = true
				return finish(partial, true)
			}
			_ = p.Store.AddUsage(ctx, user.ID, totalPrompt, totalCompletion, toolLoops, len(job.Messages), 0)
			return Result{}, err
		}

		if len(turn.ToolCalls) == 0 {
			reply = turn.Reply
			break
		}

		toolLoops++
		asst := turn.RawAssistant
		if asst.Role == "" {
			asst = hermes.Message{Role: "assistant", Content: turn.Reply, ToolCalls: turn.ToolCalls}
		}
		msgs = append(msgs, asst)
		for _, call := range turn.ToolCalls {
			out, err := ex.Apply(ctx, call)
			if err != nil {
				out = "error: " + err.Error()
			} else if call.Name == memory.ToolUpsertNote || call.Name == memory.ToolAddMemory ||
				call.Name == memory.ToolCompleteNote {
				memoryWrites++
			}
			id := call.ID
			if id == "" {
				id = "call_0"
			}
			msgs = append(msgs, hermes.Message{
				Role:       "tool",
				ToolCallID: id,
				Name:       call.Name,
				Content:    out,
			})
		}
	}

	// PHYLL_OPS fallback: Hermes ignores client function tools, so Phyll's shop/social
	// tools are reached through a hidden marker. Run the ops, feed results back, and let
	// Hermes write the real reply. Gates (preview → confirm, PHYLL_LIVE) stay in the client.
	if ex.Phyll != nil && !cancelled {
		for round := 0; round < maxPhyllOpsRounds; round++ {
			cleanedReply, ops, found, perr := memory.ExtractPhyllOps(reply)
			if !found {
				break
			}
			reply = cleanedReply
			if ctx.Err() != nil {
				break
			}
			results := memory.RunPhyllOps(ctx, ex, ops, perr)
			asstText := strings.TrimSpace(cleanedReply)
			if asstText == "" {
				asstText = "(checking the shop/social tools)"
			}
			msgs = append(msgs,
				hermes.Message{Role: "assistant", Content: asstText},
				hermes.Message{Role: "user", Content: results},
			)
			turn, err := p.chat(ctx, msgs, tools)
			// Match the live accounting above: peak prompt once, completion summed.
			if turn.PromptTokens > totalPrompt {
				totalPrompt = turn.PromptTokens
			}
			totalCompletion += turn.CompletionTokens
			if err != nil || strings.TrimSpace(turn.Reply) == "" {
				break // keep the cleaned pre-ops reply
			}
			reply = turn.Reply
		}
		reply = memory.StripPhyllOps(reply)
	}

	cleaned, nOps, _ := memory.ParseAndApplyFallbackOps(ctx, ex, reply)
	reply = cleaned
	memoryWrites += nOps
	if memoryWrites == 0 && combined != "" {
		_ = memory.HeuristicPersist(ctx, ex, combined)
	}
	// Model owns the reply; if it forgot to queue a draft on a clear text-intent, do it now.
	if errandsOn {
		if !cancelled && ex.PendingCard == "" && (relayflow.LooksLikeTextIntent(combined) || errand.LooksLikeErrandRequest(combined)) {
			if card := p.fallbackErrandDraft(ctx, user, combined); card != "" {
				ex.PendingCard = card
				reply = "Here's the draft, check it 👇"
			}
		}
		if !cancelled && ex.PendingCard != "" {
			if ReplyDeniesSending(reply) {
				reply = "Here's the draft, check it 👇" // never pair a draft card with "I can't send"
			}
			reply = strings.TrimSpace(strings.TrimSpace(reply) + "\n\n" + ex.PendingCard)
		}
	} else if !cancelled && relayflow.LooksLikeTextIntent(combined) {
		if _, err := p.Store.LatestPendingRelay(ctx, user.ID); err != nil {
			if draft, derr := relayflow.EnsureDraftFromIntent(ctx, p.Store, user, combined); derr == nil && draft != "" {
				if !strings.Contains(strings.ToLower(reply), "yes") {
					reply = strings.TrimSpace(reply + "\n\nDraft I'll send:\n" + draft + "\n\nReply *YES* to send, or *NO* to cancel.")
				}
			}
		}
	}
	return finish(reply, cancelled)
}

// fallbackErrandDraft drafts an errand from a plain "text Pete hey" when the model forgot to.
func (p *Pipeline) fallbackErrandDraft(ctx context.Context, user store.User, combined string) string {
	// Preferred: let the errand agent compose contact, first text, goal and limits from the request.
	if c, ok := p.Errands.(interface {
		DraftFromRequest(ctx context.Context, user store.User, request string) (errand.Errand, string, error)
	}); ok {
		if _, card, err := c.DraftFromRequest(ctx, user, combined); err == nil && card != "" {
			return card
		} else if err != nil {
			log.Printf("errands: fallback compose: %v", err)
		}
	}
	if !relayflow.LooksLikeTextIntent(combined) {
		return ""
	}
	m := relayflow.ReTextIntent.FindStringSubmatch(strings.TrimSpace(combined))
	if m == nil {
		return ""
	}
	rest := strings.TrimLeft(strings.TrimSpace(m[1]), " :,-")
	contactQ, message := relayflow.SplitContactMessage(rest)
	if strings.TrimSpace(message) == "" || strings.EqualFold(strings.TrimSpace(message), "hey") {
		return "" // nothing worth sending yet; the model asks what to say
	}
	_, card, err := p.Errands.Draft(ctx, user, contactQ, message, "", "")
	if err != nil {
		return ""
	}
	return card
}

func (p *Pipeline) interruptHermes() {
	if intr, ok := p.Hermes.(hermes.Interrupter); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = intr.InterruptActive(ctx)
	}
}

func (p *Pipeline) chat(ctx context.Context, msgs []hermes.Message, tools []hermes.ToolDef) (hermes.TurnResult, error) {
	if tc, ok := p.Hermes.(hermes.ToolChatter); ok {
		return tc.ChatTools(ctx, msgs, tools)
	}
	return p.Hermes.Chat(ctx, msgs)
}

// RunWithInject processes the job, then mid-run injected messages as follow-ups.
// A cancel inject aborts the in-flight Hermes HTTP call immediately.
func (p *Pipeline) RunWithInject(ctx context.Context, user store.User, job queue.Job, inject <-chan queue.Inbound) (Result, []queue.Inbound, error) {
	// Multi-line: "Stopped." notices below use the job's line.
	ctx = waline.With(ctx, JobLine(job))
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	var (
		mu         sync.Mutex
		pending    []queue.Inbound
		cancelSeen bool
	)

	if inject != nil {
		go func() {
			for {
				select {
				case <-runCtx.Done():
					return
				case msg, ok := <-inject:
					if !ok {
						return
					}
					mu.Lock()
					if msg.CancelJob {
						cancelSeen = true
						pending = append(pending, msg)
						mu.Unlock()
						// Only an explicit stop/cancel aborts the in-flight task.
						p.interruptHermes()
						cancelRun()
						continue
					}
					// Mid-task messages queue and are answered after the current task finishes.
					pending = append(pending, msg)
					mu.Unlock()
				}
			}
		}()
	}

	// Also honour cancel:<jobID> written by the gateway without waiting for inject body.
	if p.Cancel != nil {
		go func() {
			t := time.NewTicker(400 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-runCtx.Done():
					return
				case <-t.C:
					if c, _ := p.Cancel.IsCancelled(context.Background(), job.ID); c {
						mu.Lock()
						cancelSeen = true
						mu.Unlock()
						p.interruptHermes()
						cancelRun()
						return
					}
				}
			}
		}()
	}

	res, err := p.Run(runCtx, user, job)

	mu.Lock()
	batch := append([]queue.Inbound(nil), pending...)
	pending = pending[:0]
	wasCancel := cancelSeen
	cancelSeen = false
	mu.Unlock()

	if wasCancel {
		nonStop := make([]queue.Inbound, 0, len(batch))
		for _, m := range batch {
			b := strings.ToLower(strings.TrimSpace(m.Body))
			if b == "" || b == "stop" || strings.HasPrefix(b, "stop ") ||
				strings.HasPrefix(b, "stop,") || strings.HasPrefix(b, "cancel") || b == "never mind" {
				continue
			}
			nonStop = append(nonStop, m)
		}
		res.Reply = "Stopped."
		res.Cancelled = true
		_ = p.Store.AppendMessage(ctx, user.ID, "out", "", res.Reply)
		if p.Outbound != nil && user.PhoneE164 != "" {
			_ = p.Outbound.Send(ctx, user.PhoneE164, res.Reply)
		}
		if len(nonStop) == 0 {
			return res, drainPending(&mu, &pending), nil
		}
		batch = nonStop
	} else if err != nil {
		return res, drainPending(&mu, &pending), err
	} else if res.Cancelled && len(batch) == 0 {
		if res.Reply == "" {
			res.Reply = "Stopped."
		}
		_ = p.Store.AppendMessage(ctx, user.ID, "out", "", res.Reply)
		if p.Outbound != nil && user.PhoneE164 != "" {
			_ = p.Outbound.Send(ctx, user.PhoneE164, res.Reply)
		}
		return res, drainPending(&mu, &pending), nil
	}

	// Queued mid-task messages run after the current task finishes (never cancel it).
	for len(batch) > 0 {
		follow := queue.Job{ID: job.ID + "-inject", UserID: job.UserID, Messages: batch}
		r2, err2 := p.Run(ctx, user, follow)
		if err2 != nil {
			return r2, drainPending(&mu, &pending), err2
		}
		res.Reply = r2.Reply
		res.PromptTokens += r2.PromptTokens
		res.CompletionTokens += r2.CompletionTokens
		res.ToolLoops += r2.ToolLoops
		res.Cancelled = false

		mu.Lock()
		batch = append([]queue.Inbound(nil), pending...)
		pending = pending[:0]
		wasCancel = cancelSeen
		cancelSeen = false
		mu.Unlock()
		if wasCancel {
			res.Cancelled = true
			break
		}
	}

	leftover := drainPending(&mu, &pending)
	return res, leftover, nil
}

func drainPending(mu *sync.Mutex, pending *[]queue.Inbound) []queue.Inbound {
	mu.Lock()
	defer mu.Unlock()
	out := append([]queue.Inbound(nil), (*pending)...)
	*pending = nil
	return out
}

func isFreshUserTurn(b memory.Bundle) bool {
	if len(b.WorkingNotes) > 0 || len(b.LongTerm) > 0 {
		return false
	}
	for _, m := range b.RecentTurns {
		if m.Direction == "out" {
			return false
		}
	}
	return true
}

func combineBodies(msgs []queue.Inbound) string {
	var parts []string
	for _, m := range msgs {
		if strings.TrimSpace(m.Body) != "" {
			parts = append(parts, m.Body)
		}
	}
	return strings.Join(parts, "\n")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…"
}

// withBudgetNotice keeps any partial answer and appends the daily-limit note.
func withBudgetNotice(partial string) string {
	partial = strings.TrimSpace(partial)
	if partial == "" || partial == budgetReply {
		return budgetReply
	}
	if strings.Contains(partial, budgetReply) {
		return partial
	}
	return partial + "\n\n" + budgetReply
}

// SessionIDFor is the Hermes session for a workspace: "kiki2-<workspace>", plus "-<tag>" when
// KIKI2_SESSION_EPOCHS lists the workspace ("u_254...=tag,u_254...=tag2"). Bumping a tag starts a
// fresh Hermes history for that user (the old session stays untouched in Hermes). Postgres
// memory, working notes and workspace files are unaffected.
func SessionIDFor(workspaceID string) string {
	base := "kiki2-" + workspaceID
	for _, kv := range strings.Split(os.Getenv("KIKI2_SESSION_EPOCHS"), ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if !ok || strings.TrimSpace(k) != workspaceID {
			continue
		}
		if tag := sandbox.SanitizeSessionID(strings.TrimSpace(v)); tag != "" {
			return base + "-" + tag
		}
	}
	return base
}
