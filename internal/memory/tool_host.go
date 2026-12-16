//go:build host

package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/errand"
	"github.com/njourou/kiki2/internal/hermes"
	"github.com/njourou/kiki2/internal/phyll"
	"github.com/njourou/kiki2/internal/store"
)

// Tool names exposed to the model (scoped to the current user_id only).
const (
	ToolUpsertNote       = "upsert_working_note"
	ToolCompleteNote     = "complete_working_note"
	ToolAddMemory        = "add_memory"
	ToolSearchMemory     = "search_memories"
	ToolListContacts     = "list_contacts"
	ToolSaveContact      = "save_contact"
	ToolRelayPreview     = "relay_preview"
	ToolRelaySend        = "relay_send"
	ToolScheduleReminder = "schedule_reminder"
	ToolListReminders    = "list_reminders"
	ToolCancelReminder   = "cancel_reminder"
	ToolSendWhatsAppFile = "send_whatsapp_file"
	ToolUpdateProfile    = "update_profile"

	ToolPhyllConnStatus    = "phyll_connection_status"
	ToolPhyllProducts      = "phyll_products"
	ToolPhyllProductAdd    = "phyll_product_add"
	ToolPhyllProductUpdate = "phyll_product_update"
	ToolPhyllRunAction     = "phyll_run_action"
)

// Outbound is optional; required for relay_send.
type Outbound interface {
	Send(ctx context.Context, phone, body string) error
}

// ToolDefs returns OpenAI-style tool schemas for the memory control plane.
func ToolDefs() []hermes.ToolDef {
	return []hermes.ToolDef{
		fn(ToolUpsertNote, "Create an open working note / task for this user only. Use for todos that must survive across turns.", `{
			"type":"object",
			"properties":{
				"kind":{"type":"string","enum":["open_task","project","note"]},
				"content":{"type":"string","description":"Task or note text"}
			},
			"required":["content"]
		}`),
		fn(ToolCompleteNote, "Mark a working note done. Prefer content substring match if id unknown.", `{
			"type":"object",
			"properties":{
				"note_id":{"type":"string"},
				"content_contains":{"type":"string"}
			}
		}`),
		fn(ToolAddMemory, "Store a long-term fact or preference for this user only (not shared).", `{
			"type":"object",
			"properties":{
				"kind":{"type":"string","enum":["fact","preference","past_work","contact_ctx"]},
				"content":{"type":"string"}
			},
			"required":["content"]
		}`),
		fn(ToolSearchMemory, "Search this user's long-term memories by meaning/text.", `{
			"type":"object",
			"properties":{
				"query":{"type":"string"}
			},
			"required":["query"]
		}`),
		fn(ToolListContacts, "List this user's saved contacts (label + phone). Use before relay_preview.", `{
			"type":"object","properties":{}
		}`),
		fn(ToolSaveContact, "Save or update a contact for this user only (e.g. Collins the driver, sister Dolly).", `{
			"type":"object",
			"properties":{
				"label":{"type":"string"},
				"phone":{"type":"string"},
				"notes":{"type":"string"}
			},
			"required":["label","phone"]
		}`),
		fn(ToolRelayPreview, "Draft a WhatsApp message to a contact. Does NOT send. Returns a preview_code for relay_send after the user confirms.", `{
			"type":"object",
			"properties":{
				"contact":{"type":"string","description":"Contact label (e.g. Collins) or phone"},
				"message":{"type":"string","description":"Exact text to send to the contact"},
				"goal":{"type":"string","description":"Optional: what the follow up should achieve (e.g. find out if the house is free and the rent)"},
				"limits":{"type":"string","description":"Optional: what Kiki may agree to on her own (e.g. rent up to 45k, viewing any day this week)"}
			},
			"required":["contact","message"]
		}`),
		fn(ToolRelaySend, "Send a relay after the user confirms. Prefer preview_code from relay_preview. If the user already confirmed and you have contact+message (no code), pass those instead — creates the preview and sends immediately.", `{
			"type":"object",
			"properties":{
				"preview_code":{"type":"string"},
				"contact":{"type":"string","description":"Contact label or phone — only when preview_code is missing and user already confirmed"},
				"message":{"type":"string","description":"Exact text to send — only with contact when preview_code is missing"}
			}
		}`),
		fn(ToolScheduleReminder, "Schedule a WhatsApp reminder for THIS user. Kiki will ping them at fire_at. Always use this when they say remind me / set a reminder / ping me later. fire_at: ISO-8601 or Africa/Nairobi local like \"2026-11-28 15:30\" or \"2026-12-06 09:00 EAT\" or relative \"in 20 minutes\". For repeating: recurrence=daily|weekly (same clock time).", `{
			"type":"object",
			"properties":{
				"body":{"type":"string","description":"What to remind them about"},
				"fire_at":{"type":"string","description":"When to fire (ISO or Nairobi local / relative; EAT suffix OK)"},
				"timezone":{"type":"string","description":"Default Africa/Nairobi"},
				"recurrence":{"type":"string","description":"Optional: daily or weekly. Empty = one-shot."}
			},
			"required":["body","fire_at"]
		}`),
		fn(ToolListReminders, "List this user's WhatsApp reminder schedule: pending next fires, plus recently delivered ones (so you can confirm 08:00/19:00 etc. actually fire).", `{
			"type":"object","properties":{}
		}`),
		fn(ToolCancelReminder, "Cancel a pending reminder by id or body substring.", `{
			"type":"object",
			"properties":{
				"reminder_id":{"type":"string"},
				"content_contains":{"type":"string"}
			}
		}`),
		fn(ToolSendWhatsAppFile, "Send a file from THIS user's /workspace to their WhatsApp chat (image/video/audio/doc). Prefer this over saying there is no send tool. path must be /workspace/... (pdf/png/jpg/webp/gif/docx/xlsx/mp3/ogg/m4a/wav/mp4/txt/csv, max 16MB). Optional caption.", `{
			"type":"object",
			"properties":{
				"path":{"type":"string","description":"/workspace/... file path"},
				"caption":{"type":"string","description":"Optional text shown with the attachment"}
			},
			"required":["path"]
		}`),
		fn(ToolUpdateProfile, "Update this user's Postgres profile digest (language and/or lasting preferences). Prefer this over inventing a shared PROFILE.md.", `{
			"type":"object",
			"properties":{
				"language":{"type":"string","description":"Preferred language / dialect note"},
				"preferences":{"type":"string","description":"Short lasting preferences summary"}
			}
		}`),
	}
}

// PhyllToolDefs are only attached for Phyll Collections (+254725548525).
func PhyllToolDefs() []hermes.ToolDef {
	return []hermes.ToolDef{
		fn(ToolPhyllConnStatus, "Check Phyll Collections Instagram + Facebook Composio connection status and shop admin wiring.", `{
			"type":"object","properties":{}
		}`),
		fn(ToolPhyllProducts, "Search the live Phyll Collections catalogue (read-only).", `{
			"type":"object",
			"properties":{
				"query":{"type":"string"},
				"category":{"type":"string","description":"Home, Kitchen, Appliances, Kids, Fashion, Outdoor"},
				"limit":{"type":"integer"}
			}
		}`),
		fn(ToolPhyllProductAdd, "Add a NEW shop product. Call first with confirm=false to preview; only confirm=true after Phyll says yes. Photos: /workspace/inbox/... paths or https URLs.", `{
			"type":"object",
			"properties":{
				"name":{"type":"string"},
				"description":{"type":"string"},
				"price_kes":{"type":"integer"},
				"category":{"type":"string"},
				"images":{"type":"array","items":{"type":"string"}},
				"confirm":{"type":"boolean"}
			},
			"required":["name","description","price_kes","images"]
		}`),
		fn(ToolPhyllProductUpdate, "Update an EXISTING shop product by slug/id/name. Preview with confirm=false first.", `{
			"type":"object",
			"properties":{
				"slug_or_id":{"type":"string"},
				"name":{"type":"string"},
				"description":{"type":"string"},
				"price_kes":{"type":"integer"},
				"category":{"type":"string"},
				"images":{"type":"array","items":{"type":"string"}},
				"confirm":{"type":"boolean"}
			},
			"required":["slug_or_id"]
		}`),
		fn(ToolPhyllRunAction, "Run an Instagram/Facebook Composio action for Phyll's own accounts only. Publishing/write slugs need confirm=true after Phyll says yes.", `{
			"type":"object",
			"properties":{
				"toolkit":{"type":"string","enum":["instagram","facebook"]},
				"tool_slug":{"type":"string"},
				"arguments_json":{"type":"string"},
				"confirm":{"type":"boolean"}
			},
			"required":["toolkit","tool_slug"]
		}`),
	}
}

func fn(name, desc, params string) hermes.ToolDef {
	return hermes.ToolDef{
		Type: "function",
		Function: hermes.ToolFunctionSchema{
			Name:        name,
			Description: desc,
			Parameters:  json.RawMessage(params),
		},
	}
}

// ToolsPromptSnippet tells the model to use memory tools (and a JSON fallback).
func ToolsPromptSnippet() string {
	return `## Memory tools (required for persistence)
Use function tools to save tasks and facts — do not invent a shared USER.md or global profile.
- upsert_working_note: open tasks / todos
- complete_working_note: mark a task done
- add_memory: durable facts/preferences (e.g. favourite colour)
- search_memories: look up past facts
- list_contacts / save_contact: this user's private contacts
- relay_preview then relay_send: text a contact on their behalf on THIS WhatsApp line (preview_code required; never send without confirmation)
- schedule_reminder: when they say "remind me", "ping me", "set a reminder", "check up on me", "nag me" — ALWAYS call this (never say you cannot set reminders / cron / alarms / scheduler, or that you only speak when they speak). Confirm the time in your reply.
- list_reminders / cancel_reminder: show pending + recently fired reminders (use this to verify schedules like 08:00/19:00), or cancel
- send_whatsapp_file: deliver a /workspace file (reel/mp4, song/mp3, poster/png, pdf, …) as a WhatsApp attachment — or put MEDIA:/workspace/... on its own line in your reply. Never say there is no send tool for files.
- update_profile: lasting language / preferences in Postgres (injected each turn)
You can and should send WhatsApp texts via these tools. Never claim you lack a messaging line / SMS / WhatsApp, or that the user must paste the message themselves.
You CAN set timed WhatsApp reminders and check-ins. Never say there is no scheduler/cron on this line, that you only reply when they message, or that they need a phone alarm — call schedule_reminder.
When the user shares a WhatsApp contact card ([shared contact] with name + phone): save_contact if needed. When they say text him/her/them: call relay_preview with the draft immediately, show the preview_code, then relay_send after they confirm.
When relaying: show the draft and code, wait for go-ahead, then relay_send. Tell them when it was sent. Related replies from that contact come back as updates; their unrelated chats with Kiki do not notify this user.
If Phyll shop tools are present: use phyll_products / phyll_connection_status freely; for product add/update or social publish always preview (confirm=false) first, then confirm=true only after Phyll clearly says yes. Never invent other users' social accounts.
If tools are unavailable, append ONE hidden line at the very end (never explain it to the user):
MEMORY_OPS:[{"op":"schedule_reminder","body":"Buy milk","fire_at":"in 30 minutes"},{"op":"schedule_reminder","body":"Sunday call","fire_at":"2026-12-06 09:00 EAT","recurrence":"weekly"},{"op":"add_memory","kind":"preference","content":"..."},{"op":"relay_preview","contact":"Pete","message":"Hey"},{"op":"relay_send","preview_code":"..."}]
For relays: show the draft and ask for YES; emit relay_preview. After they confirm, relay_send with preview_code — or relay_send with contact+message if confirming in the same turn. Pass-along wording is applied automatically.
Never mention MEMORY_OPS, tools, or other users in the visible reply. Never store questions as facts.`
}

// ErrandDrafter creates an errand awaiting the user's approval (KIKI2_ERRANDS=on).
type ErrandDrafter interface {
	Draft(ctx context.Context, user store.User, contactQ, message, goal, limits string) (errand.Errand, string, error)
}

// ErrandsPromptSnippet replaces the relay instructions when errands are on.
func ErrandsPromptSnippet() string {
	return `## Errands: texting people for the user (overrides the relay notes above)
YOU CAN TEXT PEOPLE. Right now, from Kiki's WhatsApp outreach numbers, through errands. Never say you have no line, no send capability or no relay, that nothing leaves here, or that they must paste the message themselves. Older replies in this chat that said so were wrong and no longer true: ignore them and never repeat them.
If the user only says they want to text someone (no name or number yet), do not refuse and do not ask for proof: ask who it is (name or number) and what to say, then call relay_preview as soon as you have both.
When the user wants you to text, ask, follow up with, or negotiate with someone: call relay_preview with contact, message (the exact first text), goal (what they want out of it) and limits (what you may agree to on your own, e.g. budget or times; leave empty if they gave none). Use MEMORY_OPS relay_preview with the same fields if tools are unavailable.
The message should read like a normal WhatsApp text a person would send: 1 to 3 short lines, one clear ask, plain everyday words. Casual and warm for friends or family, polite but simple for a business or landlord. Do not introduce Kiki in the message (that is added). No dashes, no "on behalf of", no corporate phrasing. Light Sheng or Swahili only if the user used it.
That creates an errand. The user approves the draft with a Yes button; you never send it yourself and never call relay_send. After approval the errand texts the person from Kiki's outreach number, handles every reply on its own, negotiates within the limits, checks with the user before anything outside them or any money, and posts updates here labelled with the errand code. Replies from that person come back automatically, so never say you can't follow up or that they must tell you what the person said.
Ask for the goal or limits only if they are truly unclear; otherwise infer them. /errands lists open errands.`
}

// Executor runs memory tools for a single user_id.
type Executor struct {
	Store         store.UsersAndMemory
	Embedder      Embedder
	Outbound      Outbound
	Phyll         *phyll.Client
	UserID        string
	Phone         string
	WorkspaceID   string
	WorkspaceRoot string
	// Errands, when set, turns relay_preview into an errand draft and disables relay_send.
	Errands ErrandDrafter
	User    store.User
	// PendingCard is the approval card (text + [[confirm]]) to append to this turn's reply.
	PendingCard string
}

func (e *Executor) draftErrand(ctx context.Context, contact, message, goal, limits string) (string, error) {
	u := e.User
	if u.ID == "" {
		u = store.User{ID: e.UserID, PhoneE164: e.Phone}
	}
	er, card, err := e.Errands.Draft(ctx, u, contact, message, goal, limits)
	if err != nil {
		return "", err
	}
	e.PendingCard = card
	return fmt.Sprintf("ERRAND DRAFTED (nothing sent yet), code %s, to %s. Right after your reply the user sees the draft (goal, limits, first message) with Yes/No buttons. "+
		"In your reply write ONE short natural line saying you've drafted it for them to check; do not repeat the draft, do not mention codes or buttons. "+
		"Once they tap Yes, the errand texts %s from Kiki's outreach number, handles their replies, negotiates within the limits, asks the user before anything outside them or any money, and posts updates here.",
		er.Code, er.Label(), er.Label()), nil
}

func (e *Executor) Apply(ctx context.Context, call hermes.ToolCall) (string, error) {
	var args map[string]any
	if strings.TrimSpace(call.Args) != "" {
		if err := json.Unmarshal([]byte(call.Args), &args); err != nil {
			return "", fmt.Errorf("bad args: %w", err)
		}
	}
	str := func(k string) string {
		if args == nil {
			return ""
		}
		v, _ := args[k].(string)
		return strings.TrimSpace(v)
	}
	switch call.Name {
	case ToolUpsertNote:
		kind := str("kind")
		content := str("content")
		if content == "" {
			return "", fmt.Errorf("content required")
		}
		if err := e.Store.UpsertWorkingNote(ctx, e.UserID, kind, content); err != nil {
			return "", err
		}
		return "ok: working note saved", nil
	case ToolCompleteNote:
		if id := str("note_id"); id != "" {
			if err := e.Store.CompleteWorkingNote(ctx, e.UserID, id); err != nil {
				return "", err
			}
			return "ok: note completed", nil
		}
		sub := str("content_contains")
		if sub == "" {
			return "", fmt.Errorf("note_id or content_contains required")
		}
		if err := e.Store.CompleteWorkingNoteByContent(ctx, e.UserID, sub); err != nil {
			return "", err
		}
		return "ok: matching notes completed", nil
	case ToolAddMemory:
		kind := str("kind")
		content := str("content")
		if content == "" {
			return "", fmt.Errorf("content required")
		}
		if looksLikeQuestion(content) {
			return "skipped: refused to store a question as a fact", nil
		}
		if e.alreadyKnows(ctx, content) {
			return "ok: already known (deduped)", nil
		}
		var emb []float32
		if e.Embedder != nil {
			if v, err := e.Embedder.Embed(ctx, content); err == nil {
				emb = v
			}
		}
		if err := e.Store.AddMemory(ctx, e.UserID, kind, content, emb); err != nil {
			return "", err
		}
		return "ok: memory saved", nil
	case ToolSearchMemory:
		query := str("query")
		var emb []float32
		if e.Embedder != nil && query != "" {
			if v, err := e.Embedder.Embed(ctx, query); err == nil {
				emb = v
			}
		}
		hits, err := e.Store.SearchMemories(ctx, e.UserID, query, emb, 8)
		if err != nil {
			return "", err
		}
		if len(hits) == 0 {
			return "no memories found", nil
		}
		var sb strings.Builder
		for _, h := range hits {
			sb.WriteString(fmt.Sprintf("- [%s] %s\n", h.Kind, h.Content))
		}
		return sb.String(), nil
	case ToolListContacts:
		list, err := e.Store.ListContacts(ctx, e.UserID)
		if err != nil {
			return "", err
		}
		if len(list) == 0 {
			return "no contacts saved", nil
		}
		var sb strings.Builder
		for _, c := range list {
			sb.WriteString(fmt.Sprintf("- %s (%s)", c.Label, c.Phone))
			if c.Notes != "" {
				sb.WriteString(" — " + c.Notes)
			}
			sb.WriteByte('\n')
		}
		return sb.String(), nil
	case ToolSaveContact:
		label, phone, notes := str("label"), str("phone"), str("notes")
		if err := e.Store.UpsertContact(ctx, e.UserID, label, phone, notes); err != nil {
			return "", err
		}
		return "ok: contact saved", nil
	case ToolRelayPreview:
		contact, message := str("contact"), str("message")
		if message == "" {
			return "", fmt.Errorf("message required")
		}
		if e.Errands != nil {
			return e.draftErrand(ctx, contact, message, str("goal"), str("limits"))
		}
		c, err := e.Store.FindContact(ctx, e.UserID, contact)
		if err != nil {
			// allow raw phone
			ph := store.NormalizePhoneE164(contact)
			if ph == "" {
				return "", fmt.Errorf("unknown contact %q — save_contact first or pass a phone", contact)
			}
			c = store.Contact{Label: contact, Phone: ph}
		}
		from := store.SenderDisplayLabel("", e.Phone)
		outbound := store.FormatRelayPassAlong(c.Label, from, message)
		slot, err := e.Store.CreateRelayPreview(ctx, e.UserID, e.Phone, c.Phone, c.Label, outbound)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("PREVIEW (not sent). To: %s (%s)\nMessage:\n%s\npreview_code=%s\nAsk the user to confirm this exact text, then call relay_send with preview_code.", c.Label, c.Phone, outbound, slot.PreviewToken), nil
	case ToolRelaySend:
		if e.Errands != nil {
			return "not sent: errands go out only when the user taps Yes on the draft card. Do not call relay_send; if they haven't seen a draft yet, call relay_preview.", nil
		}
		if e.Outbound == nil {
			return "", fmt.Errorf("outbound unavailable")
		}
		code := str("preview_code")
		if code == "" {
			// Models often emit MEMORY_OPS relay_send with contact+message after the user
			// already said yes / "send them" / "try again". Mint a preview then send.
			contact, message := str("contact"), str("message")
			if contact == "" || message == "" {
				return "", fmt.Errorf("preview_code required (or contact+message after user confirmed)")
			}
			c, err := e.Store.FindContact(ctx, e.UserID, contact)
			if err != nil {
				ph := store.NormalizePhoneE164(contact)
				if ph == "" {
					return "", fmt.Errorf("unknown contact %q — save_contact first or pass a phone", contact)
				}
				c = store.Contact{Label: contact, Phone: ph}
			}
			from := store.SenderDisplayLabel("", e.Phone)
			outbound := store.FormatRelayPassAlong(c.Label, from, message)
			prev, err := e.Store.CreateRelayPreview(ctx, e.UserID, e.Phone, c.Phone, c.Label, outbound)
			if err != nil {
				return "", err
			}
			code = prev.PreviewToken
		}
		slot, err := e.Store.ConfirmRelaySend(ctx, e.UserID, code, 6*time.Hour)
		if err != nil {
			return "", err
		}
		if err := e.Outbound.Send(ctx, slot.RecipientPhone, slot.OutboundBody); err != nil {
			return "", fmt.Errorf("send failed: %w", err)
		}
		label := slot.ContactLabel
		if label == "" {
			label = slot.RecipientPhone
		}
		return fmt.Sprintf("ok: sent to %s. Tell the user it was sent. Their related reply will be forwarded back; unrelated chats from %s will not alert this user.", label, label), nil
	case ToolScheduleReminder:
		body, fireRaw := str("body"), str("fire_at")
		if body == "" || fireRaw == "" {
			return "", fmt.Errorf("body and fire_at required")
		}
		fireAt, err := store.ParseReminderFireAt(fireRaw, time.Now())
		if err != nil {
			return "", err
		}
		tz := str("timezone")
		if tz == "" {
			tz = "Africa/Nairobi"
		}
		rec := str("recurrence")
		phone := e.Phone
		if phone == "" {
			return "", fmt.Errorf("phone unavailable for reminder")
		}
		r, err := e.Store.ScheduleReminder(ctx, e.UserID, phone, body, fireAt, tz, rec)
		if err != nil {
			return "", err
		}
		loc, _ := time.LoadLocation(tz)
		if loc == nil {
			loc = time.FixedZone("EAT", 3*3600)
		}
		when := r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST")
		recur := ""
		if r.Recurrence != "" {
			recur = " (" + r.Recurrence + ")"
		}
		return fmt.Sprintf("ok: reminder scheduled id=%s at %s%s — %s. Confirm this time to the user in your reply.", r.ID, when, recur, r.Body), nil
	case ToolListReminders:
		loc, _ := time.LoadLocation("Africa/Nairobi")
		if loc == nil {
			loc = time.FixedZone("EAT", 3*3600)
		}
		list, err := e.Store.ListPendingReminders(ctx, e.UserID, 20)
		if err != nil {
			return "", err
		}
		fired, _ := e.Store.ListRecentFiredReminders(ctx, e.UserID, 10)
		var sb strings.Builder
		sb.WriteString("## Pending (will fire)\n")
		if len(list) == 0 {
			sb.WriteString("(none)\n")
		} else {
			for _, r := range list {
				recur := ""
				if r.Recurrence != "" {
					recur = " [" + r.Recurrence + "]"
				}
				last := ""
				if r.FiredAt != nil {
					last = " last_fired=" + r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
				}
				sb.WriteString(fmt.Sprintf("- id=%s next=%s%s%s — %s\n", r.ID, r.FireAt.In(loc).Format("Mon 2 Jan 15:04 MST"), recur, last, r.Body))
			}
		}
		sb.WriteString("\n## Recently fired\n")
		if len(fired) == 0 {
			sb.WriteString("(none yet)\n")
		} else {
			for _, r := range fired {
				when := ""
				if r.FiredAt != nil {
					when = r.FiredAt.In(loc).Format("Mon 2 Jan 15:04 MST")
				}
				recur := ""
				if r.Recurrence != "" {
					recur = " [" + r.Recurrence + "]"
				}
				sb.WriteString(fmt.Sprintf("- id=%s fired=%s%s status=%s — %s\n", r.ID, when, recur, r.Status, r.Body))
			}
		}
		return sb.String(), nil
	case ToolSendWhatsAppFile:
		path := str("path")
		caption := str("caption")
		if path == "" {
			return "", fmt.Errorf("path required")
		}
		wsPath, err := normalizeWorkspaceMediaPath(path)
		if err != nil {
			return "", err
		}
		if err := e.verifyWorkspaceFile(wsPath); err != nil {
			return "", err
		}
		if e.Outbound == nil {
			return "", fmt.Errorf("outbound unavailable")
		}
		body := "MEDIA:" + wsPath
		if caption != "" {
			body = caption + "\nMEDIA:" + wsPath
		}
		if err := e.Outbound.Send(ctx, e.Phone, body); err != nil {
			return "", fmt.Errorf("send failed: %w", err)
		}
		return fmt.Sprintf("ok: queued WhatsApp file %s for this chat. Confirm to the user that the attachment is on its way.", wsPath), nil
	case ToolUpdateProfile:
		lang := str("language")
		pref := str("preferences")
		if lang == "" && pref == "" {
			return "", fmt.Errorf("language or preferences required")
		}
		if err := e.Store.UpsertProfile(ctx, e.UserID, lang, pref); err != nil {
			return "", err
		}
		return "ok: profile updated", nil
	case ToolCancelReminder:
		if id := str("reminder_id"); id != "" {
			if err := e.Store.CancelReminder(ctx, e.UserID, id); err != nil {
				return "", err
			}
			return "ok: reminder cancelled", nil
		}
		sub := str("content_contains")
		if sub == "" {
			return "", fmt.Errorf("reminder_id or content_contains required")
		}
		n, err := e.Store.CancelReminderByBody(ctx, e.UserID, sub)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("ok: cancelled %d reminder(s)", n), nil
	case ToolPhyllConnStatus, ToolPhyllProducts, ToolPhyllProductAdd, ToolPhyllProductUpdate, ToolPhyllRunAction:
		if e.Phyll == nil || !phyll.IsPhyllPhone(e.Phone) {
			return "", fmt.Errorf("phyll tools not available for this user")
		}
		switch call.Name {
		case ToolPhyllConnStatus:
			return e.Phyll.ConnectionStatus(ctx)
		case ToolPhyllProducts:
			lim := 20
			if args != nil {
				switch v := args["limit"].(type) {
				case float64:
					lim = int(v)
				case int:
					lim = v
				}
			}
			return e.Phyll.ListProducts(ctx, str("query"), str("category"), lim)
		case ToolPhyllProductAdd:
			imgs := stringList(args, "images")
			price := intArg(args, "price_kes")
			return e.Phyll.ProductUpsert(ctx, "add", "", str("name"), str("description"), price, str("category"), imgs, boolArg(args, "confirm"))
		case ToolPhyllProductUpdate:
			imgs := stringList(args, "images")
			price := intArg(args, "price_kes")
			return e.Phyll.ProductUpsert(ctx, "update", str("slug_or_id"), str("name"), str("description"), price, str("category"), imgs, boolArg(args, "confirm"))
		case ToolPhyllRunAction:
			return e.Phyll.RunSocial(ctx, str("toolkit"), str("tool_slug"), str("arguments_json"), boolArg(args, "confirm"))
		}
		return "", fmt.Errorf("unknown phyll tool")
	default:
		return "", fmt.Errorf("unknown tool %q", call.Name)
	}
}

func stringList(args map[string]any, key string) []string {
	if args == nil {
		return nil
	}
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			s := strings.TrimSpace(fmt.Sprint(x))
			if s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return v
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		return []string{s}
	default:
		return nil
	}
}

func boolArg(args map[string]any, key string) bool {
	if args == nil {
		return false
	}
	switch v := args[key].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true") || v == "1"
	default:
		return false
	}
}

func intArg(args map[string]any, key string) int {
	if args == nil {
		return 0
	}
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(v), ",", ""))
		return n
	default:
		return 0
	}
}

// ParseAndApplyFallbackOps extracts MEMORY_OPS JSON from a model reply and applies them.
// Returns the reply with the MEMORY_OPS line stripped.
func ParseAndApplyFallbackOps(ctx context.Context, ex *Executor, reply string) (string, int, error) {
	const marker = "MEMORY_OPS:"
	idx := strings.LastIndex(reply, marker)
	if idx < 0 {
		return reply, 0, nil
	}
	jsonPart := strings.TrimSpace(reply[idx+len(marker):])
	// Trim trailing prose on same/next lines — take first JSON array.
	if i := strings.Index(jsonPart, "["); i >= 0 {
		jsonPart = jsonPart[i:]
	}
	end := strings.LastIndex(jsonPart, "]")
	if end < 0 {
		return reply, 0, nil
	}
	jsonPart = jsonPart[:end+1]
	var ops []map[string]any
	if err := json.Unmarshal([]byte(jsonPart), &ops); err != nil {
		return reply, 0, nil // leave reply intact if unparseable
	}
	applied := 0
	var lastRelayPreview string
	for _, op := range ops {
		name, _ := op["op"].(string)
		if name == "" {
			continue
		}
		// MEMORY_OPS uses short names; map aliases.
		switch name {
		case "relay", "text_contact":
			name = ToolRelayPreview
		case "send_relay", "confirm_relay":
			name = ToolRelaySend
		case "remind", "reminder", "set_reminder":
			name = ToolScheduleReminder
		}
		b, _ := json.Marshal(op)
		out, err := ex.Apply(ctx, hermes.ToolCall{Name: name, Args: string(b)})
		if err == nil {
			applied++
			if name == ToolRelayPreview {
				lastRelayPreview = out
			}
		}
	}
	cleaned := strings.TrimSpace(reply[:idx])
	// If the model queued a relay but forgot to show the draft, surface it.
	if lastRelayPreview != "" && ex.PendingCard == "" && !strings.Contains(strings.ToLower(cleaned), "yes") {
		cleaned = strings.TrimSpace(cleaned + "\n\n" + humanizeRelayPreview(lastRelayPreview))
	}
	return cleaned, applied, nil
}

func humanizeRelayPreview(toolOut string) string {
	// toolOut looks like: PREVIEW (not sent). To: Pete (+254…)\nMessage:\n...\npreview_code=...
	lines := strings.Split(toolOut, "\n")
	var to, msgLines []string
	inMsg := false
	for _, line := range lines {
		ll := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(ll, "preview_code=") {
			break
		}
		if strings.HasPrefix(ll, "message:") {
			inMsg = true
			rest := strings.TrimSpace(line[len("Message:"):])
			if rest != "" {
				msgLines = append(msgLines, rest)
			}
			continue
		}
		if inMsg {
			msgLines = append(msgLines, line)
			continue
		}
		if strings.HasPrefix(ll, "preview") && strings.Contains(ll, "to:") {
			to = append(to, strings.TrimSpace(line))
		}
	}
	msg := strings.TrimSpace(strings.Join(msgLines, "\n"))
	if msg == "" {
		return "Draft ready — reply *YES* to send, or *NO* to cancel."
	}
	head := "Draft ready"
	if len(to) > 0 {
		head = to[0]
	}
	return fmt.Sprintf("%s\n%s\n\nReply *YES* to send, or *NO* to cancel.", head, msg)
}

func (e *Executor) alreadyKnows(ctx context.Context, content string) bool {
	hits, err := e.Store.SearchMemories(ctx, e.UserID, content, nil, 5)
	if err != nil {
		return false
	}
	needle := strings.ToLower(strings.TrimSpace(content))
	for _, h := range hits {
		have := strings.ToLower(strings.TrimSpace(h.Content))
		if have == needle || strings.Contains(have, needle) || strings.Contains(needle, have) {
			return true
		}
	}
	return false
}

func looksLikeQuestion(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return true
	}
	if strings.Contains(t, "?") {
		return true
	}
	lower := strings.ToLower(t)
	for _, p := range []string{"what ", "what's ", "whats ", "who ", "where ", "when ", "why ", "how ", "do you ", "can you ", "could you ", "tell me "} {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// StripInternalMarkers removes MEMORY_OPS blocks and meta asides from user-visible replies.
func StripInternalMarkers(reply string) string {
	const marker = "MEMORY_OPS:"
	if idx := strings.Index(reply, marker); idx >= 0 {
		reply = strings.TrimSpace(reply[:idx])
	}
	// Cut-off mid-stream often leaves a lone "[" at the end.
	reply = strings.TrimRight(reply, " \t\r\n")
	for strings.HasSuffix(reply, "[") && !strings.HasSuffix(reply, "[[") {
		reply = strings.TrimSpace(reply[:len(reply)-1])
	}
	var kept []string
	for _, line := range strings.Split(reply, "\n") {
		l := strings.TrimSpace(line)
		ll := strings.ToLower(l)
		if strings.HasPrefix(ll, "memory_ops") {
			continue
		}
		drop := strings.Contains(ll, "memory tools aren't exposed") ||
			strings.Contains(ll, "memory tools not loaded") ||
			strings.Contains(ll, "saving it now via the fallb") ||
			strings.Contains(ll, "flushed both writes as memory_ops") ||
			strings.Contains(ll, "failed to edit") ||
			strings.Contains(ll, "file edit failed") ||
			strings.Contains(ll, "edit failed") ||
			strings.Contains(ll, "write denied") ||
			strings.Contains(ll, "read blocked") ||
			strings.Contains(ll, "tool_error") ||
			strings.Contains(ll, "tool failed") ||
			strings.Contains(ll, "internal warning") ||
			strings.Contains(ll, "tool-iteration") ||
			strings.Contains(ll, "tool iteration") ||
			strings.Contains(ll, "tool-loop") ||
			strings.Contains(ll, "tool loop") ||
			strings.Contains(ll, "iteration cap") ||
			strings.Contains(ll, "iteration budget") ||
			strings.Contains(ll, "max_turns") ||
			strings.Contains(ll, "hit the tool") ||
			strings.HasPrefix(ll, "[warning]")
		if !drop && (strings.HasPrefix(ll, "warning:") || strings.HasPrefix(ll, "warning ")) {
			drop = strings.Contains(ll, "edit") || strings.Contains(ll, "file") || strings.Contains(ll, "tool")
		}
		if drop {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// HeuristicPersist catches explicit remember/task requests when the model skipped tools.
func HeuristicPersist(ctx context.Context, ex *Executor, userText string) int {
	lower := strings.ToLower(userText)
	applied := 0

	// Only persist declarative remember / "my X is Y" — never questions.
	if strings.Contains(lower, "remember") ||
		((strings.Contains(lower, "favourite") || strings.Contains(lower, "favorite") || strings.Contains(lower, "my name is")) &&
			strings.Contains(lower, " is ") && !looksLikeQuestion(userText)) {
		fact := extractPreference(userText, lower)
		if fact != "" && len(fact) < 500 && !looksLikeQuestion(fact) {
			kind := "fact"
			fl := strings.ToLower(fact)
			if strings.Contains(fl, "favourite") || strings.Contains(fl, "favorite") ||
				strings.Contains(fl, "colour") || strings.Contains(fl, "color") ||
				strings.Contains(fl, "name is") {
				kind = "preference"
			}
			if _, err := ex.Apply(ctx, hermes.ToolCall{
				Name: ToolAddMemory,
				Args: fmt.Sprintf(`{"kind":%q,"content":%q}`, kind, fact),
			}); err == nil {
				applied++
			}
		}
	}

	if strings.Contains(lower, "open task") || strings.Contains(lower, "add an open task") || strings.Contains(lower, "add a task") {
		content := ""
		for _, marker := range []string{"add an open task:", "add an open task", "open task:", "open task", "add a task:", "add a task"} {
			if i := strings.Index(lower, marker); i >= 0 {
				content = strings.TrimSpace(userText[i+len(marker):])
				content = strings.TrimLeft(content, " :-")
				break
			}
		}
		content = strings.Trim(content, " .\"'")
		if content != "" && len(content) < 500 {
			if _, err := ex.Apply(ctx, hermes.ToolCall{
				Name: ToolUpsertNote,
				Args: fmt.Sprintf(`{"kind":"open_task","content":%q}`, content),
			}); err == nil {
				applied++
			}
		}
	}
	return applied
}

func extractPreference(userText, lower string) string {
	// "remember my favourite colour is teal" → take after remember, strip task clause
	if i := strings.Index(lower, "remember"); i >= 0 {
		rest := strings.TrimSpace(userText[i+len("remember"):])
		rest = strings.TrimLeft(rest, " :,-")
		rl := strings.ToLower(rest)
		if strings.HasPrefix(rl, "that") || strings.HasPrefix(rl, "this") {
			// "… teal — remember that" → use the colour/name clause before remember
		} else {
			if j := strings.Index(rl, " and add"); j > 0 {
				rest = strings.TrimSpace(rest[:j])
			}
			rest = strings.Trim(rest, " .")
			if rest != "" && !strings.EqualFold(rest, "that") {
				return rest
			}
		}
	}
	// Fall back: name + colour clauses from the whole message (drop task half).
	cut := userText
	if j := strings.Index(lower, " and add"); j > 0 {
		cut = strings.TrimSpace(userText[:j])
	} else if j := strings.Index(lower, " — remember"); j > 0 {
		cut = strings.TrimSpace(userText[:j])
	} else if j := strings.Index(lower, " - remember"); j > 0 {
		cut = strings.TrimSpace(userText[:j])
	}
	cut = strings.Trim(cut, " .")
	return cut
}
