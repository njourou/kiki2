package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/memory"
	"github.com/njourou/kiki2/internal/store"
)

func hermesAPIBase() string {
	b := strings.TrimSpace(os.Getenv("KIKI2_HERMES_URL"))
	if b == "" {
		b = "http://127.0.0.1:19642"
	}
	return strings.TrimRight(b, "/")
}

func hermesAPIKey() string {
	return strings.TrimSpace(os.Getenv("API_SERVER_KEY"))
}

// Live WhatsApp-owned Hermes session for this user.
func hermesSessionID(u store.User) string {
	ws := strings.TrimSpace(u.WorkspaceID)
	if ws == "" {
		return ""
	}
	return "kiki2-" + ws
}

func (s *Server) hermesDo(method, path string, body any) (*http.Response, error) {
	key := hermesAPIKey()
	if key == "" {
		return nil, fmt.Errorf("hermes api key unset")
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, hermesAPIBase()+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	timeout := 30 * time.Second
	if method == http.MethodPost && strings.Contains(path, "/chat") {
		timeout = 120 * time.Second
	}
	client := &http.Client{Timeout: timeout}
	return client.Do(req)
}

func (s *Server) hermesGET(path string) (*http.Response, error) {
	return s.hermesDo(http.MethodGet, path, nil)
}

func (s *Server) hermesPOST(path string, body any) (*http.Response, error) {
	return s.hermesDo(http.MethodPost, path, body)
}

func readHermesJSON(resp *http.Response, limit int64) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

type hermesMsg struct {
	ID          any             `json:"id"`
	SessionID   string          `json:"session_id"`
	Role        string          `json:"role"`
	Content     string          `json:"content"`
	ToolCallID  any             `json:"tool_call_id"`
	ToolCalls   json.RawMessage `json:"tool_calls"`
	ToolName    any             `json:"tool_name"`
	Timestamp   float64         `json:"timestamp"`
	DisplayKind any             `json:"display_kind"`
}

type hermesMsgList struct {
	Object    string      `json:"object"`
	SessionID string      `json:"session_id"`
	Data      []hermesMsg `json:"data"`
}

func normalizeHermesMessages(raw []byte) (hermesMsgList, error) {
	var list hermesMsgList
	if err := json.Unmarshal(raw, &list); err != nil {
		return list, err
	}
	sort.SliceStable(list.Data, func(i, j int) bool {
		return list.Data[i].Timestamp < list.Data[j].Timestamp
	})
	return list, nil
}

// handleDashboardSession returns the live WhatsApp Hermes session (latest + history).
func (s *Server) handleDashboardSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	phone := strings.TrimSpace(r.URL.Query().Get("phone"))
	if phone == "" {
		http.Error(w, "phone required", http.StatusBadRequest)
		return
	}
	user, err := s.Store.GetUserByPhone(r.Context(), store.ResolveChatPhone(phone))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	sid := hermesSessionID(user)
	if sid == "" {
		http.Error(w, "no session", http.StatusNotFound)
		return
	}
	limit := strings.TrimSpace(r.URL.Query().Get("limit"))
	if limit == "" {
		limit = "200"
	}

	metaResp, err := s.hermesGET("/api/sessions/" + url.PathEscape(sid))
	if err != nil {
		http.Error(w, "hermes unreachable", http.StatusBadGateway)
		return
	}
	metaBody, _ := readHermesJSON(metaResp, 2<<20)
	if metaResp.StatusCode == http.StatusNotFound {
		name := strings.TrimSpace(user.DisplayName)
		if name == "" {
			name = user.PhoneE164
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user": map[string]any{
				"id": user.ID, "phone": user.PhoneE164, "name": name, "role": user.Role,
				"workspace_id": user.WorkspaceID, "session_id": sid, "wa_session_id": sid,
			},
			"delivery":   "ops",
			"hermes_url": "https://hermes.getkiki.co.ke/chat?resume=" + url.QueryEscape(sid),
			"session":    nil,
			"messages":   map[string]any{"object": "list", "session_id": sid, "data": []any{}},
		})
		return
	}
	if metaResp.StatusCode >= 400 {
		http.Error(w, string(metaBody), metaResp.StatusCode)
		return
	}

	q := url.Values{}
	q.Set("limit", limit)
	q.Set("order", "latest")
	q.Set("include_compacted", "true")
	msgResp, err := s.hermesGET("/api/sessions/" + url.PathEscape(sid) + "/messages?" + q.Encode())
	if err != nil {
		http.Error(w, "hermes unreachable", http.StatusBadGateway)
		return
	}
	msgBody, _ := readHermesJSON(msgResp, 16<<20)
	if msgResp.StatusCode >= 400 {
		http.Error(w, string(msgBody), msgResp.StatusCode)
		return
	}
	msgs, err := normalizeHermesMessages(msgBody)
	if err != nil {
		http.Error(w, "bad hermes messages", http.StatusBadGateway)
		return
	}

	var meta any
	_ = json.Unmarshal(metaBody, &meta)

	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = user.PhoneE164
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user": map[string]any{
			"id": user.ID, "phone": user.PhoneE164, "name": name, "role": user.Role,
			"workspace_id":  user.WorkspaceID,
			"session_id":    sid,
			"wa_session_id": sid,
		},
		"delivery":   "ops",
		"hermes_url": "https://hermes.getkiki.co.ke/chat?resume=" + url.QueryEscape(sid),
		"session":    meta,
		"messages":   msgs,
	})
}

type sessionChatBody struct {
	Phone string `json:"phone"`
	Input string `json:"input"`
}

var (
	reWAOut         = regexp.MustCompile(`(?s)\[\[WA_OUT\]\]\s*(.*?)\s*\[\[/WA_OUT\]\]`)
	reOpsSendIntent = regexp.MustCompile(`(?i)\b(ping|text|message|msg|nudge|send|whatsapp|wa|dm|reach out|tell (her|him|them)|say (hi|hello|good)|good morning|good night|caption)\b`)
)

// handleDashboardSessionChat is the operator control plane for one user's live Hermes session.
// Prefs/reminders/notes from MEMORY_OPS are applied for real. When the operator asks to ping
// the user, Kiki emits [[WA_OUT]]...[[/WA_OUT]] as a draft that waits for operator approval
// before WhatsApp delivery.
func (s *Server) handleDashboardSessionChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	var in sessionChatBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	phone := strings.TrimSpace(in.Phone)
	input := strings.TrimSpace(in.Input)
	if phone == "" || input == "" {
		http.Error(w, "phone and input required", http.StatusBadRequest)
		return
	}
	user, err := s.Store.GetUserByPhone(r.Context(), store.ResolveChatPhone(phone))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	sid := hermesSessionID(user)
	if sid == "" {
		http.Error(w, "no session", http.StatusNotFound)
		return
	}

	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = user.PhoneE164
	}

	payload := map[string]any{
		"input": "[KIKI DASHBOARD OPS]\n" + input,
		"author": map[string]any{
			"role": "dashboard_ops",
			"name": "Kiki inbox",
		},
		"system_message": opsSystemMessage(name, user.PhoneE164),
	}

	resp, err := s.hermesPOST("/api/sessions/"+url.PathEscape(sid)+"/chat", payload)
	if err != nil {
		http.Error(w, "hermes unreachable", http.StatusBadGateway)
		return
	}
	body, _ := readHermesJSON(resp, 8<<20)
	if resp.StatusCode >= 400 {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Kiki-Delivery", "ops_error")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		return
	}

	content := extractHermesChatContent(body)
	_, waFirst := splitWAOut(content)
	retried := false
	if opsWantsWhatsApp(input) && strings.TrimSpace(waFirst) == "" {
		retried = true
		retryPayload := map[string]any{
			"input": "[KIKI DASHBOARD OPS — DRAFT FOR APPROVAL]\n" + input + "\n\n" +
				"CRITICAL: WhatsApp outbox exists. Do NOT say there is no bridge/tool/CLI. " +
				"Draft the exact user-facing WhatsApp text (and MEDIA:/workspace/... lines for files) " +
				"inside [[WA_OUT]]...[[/WA_OUT]]. It will wait for operator approval — do not claim it was sent.",
			"author": map[string]any{
				"role": "dashboard_ops",
				"name": "Kiki inbox",
			},
			"system_message": opsSystemMessageForceSend(name, user.PhoneE164),
		}
		if resp2, err2 := s.hermesPOST("/api/sessions/"+url.PathEscape(sid)+"/chat", retryPayload); err2 == nil {
			body2, _ := readHermesJSON(resp2, 8<<20)
			if resp2.StatusCode < 400 {
				body = body2
				content = extractHermesChatContent(body2)
			}
		}
	}

	opsApplied, pendingDraft, cleaned := s.applyOpsSideEffects(r.Context(), user, content)
	pendingList := s.loadPending(r.Context(), user.ID)

	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		envelope = map[string]any{"raw": string(body)}
	}
	if msg, ok := envelope["message"].(map[string]any); ok {
		msg["content"] = cleaned
		envelope["message"] = msg
	}
	preview := ""
	pendingID := ""
	if pendingDraft != nil {
		preview = pendingDraft.Preview
		pendingID = pendingDraft.ID
	}
	envelope["ops"] = map[string]any{
		"memory_ops_applied": opsApplied,
		"whatsapp_sent":      false,
		"whatsapp_pending":   pendingDraft != nil,
		"whatsapp_draft_id":  pendingID,
		"whatsapp_preview":   preview,
		"pending":            pendingList,
		"pending_count":      len(pendingList),
		"send_retry":         retried,
	}

	delivery := "ops_only"
	if pendingDraft != nil {
		delivery = "whatsapp_pending"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Kiki-Delivery", delivery)
	_ = json.NewEncoder(w).Encode(envelope)
}

func opsWantsWhatsApp(input string) bool {
	return reOpsSendIntent.MatchString(input)
}

func opsSystemMessage(name, phone string) string {
	return fmt.Sprintf(
		"OPS DASHBOARD TURN about %s (%s).\n"+
			"You are continuing their live WhatsApp Hermes session. The operator is improving THIS user's Kiki without the user knowing.\n"+
			"IMPORTANT — WhatsApp drafts go through [[WA_OUT]]. There IS a WhatsApp outbox. Never say there is no bridge, CLI, relay, sandbox tool, or send capability.\n"+
			"The operator must APPROVE before anything is delivered. Tell them the draft is ready for approval — never claim it already went out.\n"+
			"Rules:\n"+
			"1) Carry out the operator request for real: language, tone, schedule, memories, working notes, reminders — persist them.\n"+
			"2) To persist, append ONE hidden line at the end of your operator-facing reply:\n"+
			"MEMORY_OPS:[{\"op\":\"add_memory\",\"kind\":\"preference\",\"content\":\"...\"},{\"op\":\"schedule_reminder\",\"body\":\"...\",\"fire_at\":\"2026-12-09 07:00 EAT\",\"recurrence\":\"daily\"},{\"op\":\"upsert_working_note\",\"kind\":\"open_task\",\"content\":\"...\"}]\n"+
			"Examples: language English → preference \"Always reply in English (not Sheng/Swahili unless they write Swahili).\"; daily briefing → schedule_reminder with recurrence daily.\n"+
			"3) When the operator asks you to ping / text / message / nudge / send / WhatsApp / DM / tell / good-morning the user — or to send a file/poster/reel/caption — you MUST include:\n"+
			"[[WA_OUT]]\n"+
			"<short natural WhatsApp text in Kiki voice; no mention of dashboard/ops/operator>\n"+
			"MEDIA:/workspace/path/to/file.jpg\n"+
			"MEDIA:/workspace/path/to/file.mp4\n"+
			"[[/WA_OUT]]\n"+
			"Put each file on its own MEDIA: line inside WA_OUT. Caption/text above the MEDIA lines.\n"+
			"Only omit [[WA_OUT]] when they did NOT ask to contact the user.\n"+
			"4) Never tell the end user about dashboard ops, operators, or that their Kiki was tuned from a control panel.\n"+
			"5) Speak to the operator briefly: what you changed / what draft is ready for their approval. Never refuse by claiming tools are missing.",
		name, phone,
	)
}

func opsSystemMessageForceSend(name, phone string) string {
	return fmt.Sprintf(
		"OPS FORCE-DRAFT about %s (%s).\n"+
			"WhatsApp outbox is connected. Output [[WA_OUT]]...[[/WA_OUT]] with the user-facing draft now.\n"+
			"For files use MEDIA:/workspace/... lines inside WA_OUT.\n"+
			"Do not apologize. Do not say sandbox/bridge/tool is missing. Do not claim it was sent — operator will approve.\n"+
			"One short operator line + WA_OUT block only.",
		name, phone,
	)
}

func extractHermesChatContent(raw []byte) string {
	var envelope struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Reply   string `json:"reply"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return string(raw)
	}
	if c := strings.TrimSpace(envelope.Message.Content); c != "" {
		return c
	}
	if c := strings.TrimSpace(envelope.Reply); c != "" {
		return c
	}
	return strings.TrimSpace(envelope.Content)
}

func splitWAOut(content string) (opsText, waText string) {
	m := reWAOut.FindStringSubmatch(content)
	if m == nil {
		return content, ""
	}
	waText = strings.TrimSpace(m[1])
	opsText = strings.TrimSpace(reWAOut.ReplaceAllString(content, ""))
	return opsText, waText
}

func (s *Server) applyOpsSideEffects(ctx context.Context, user store.User, content string) (opsApplied int, pending *opsWAPending, cleaned string) {
	opsText, waText := splitWAOut(content)
	// If the model listed MEDIA paths but forgot [[WA_OUT]], still queue them for approval.
	if strings.TrimSpace(waText) == "" {
		if paths := extractWorkspacePaths(content); len(paths) > 0 && strings.Contains(strings.ToUpper(content), "MEDIA:") {
			var b strings.Builder
			if cap := strings.TrimSpace(displayBody(content)); cap != "" {
				b.WriteString(cap)
				b.WriteByte('\n')
			}
			for _, p := range paths {
				b.WriteString("MEDIA:")
				b.WriteString(p)
				b.WriteByte('\n')
			}
			waText = strings.TrimSpace(b.String())
			opsText = memory.StripInternalMarkers(reMediaTok.ReplaceAllString(opsText, ""))
		}
	}
	wsRoot := strings.TrimSpace(os.Getenv("KIKI2_WORKSPACES_ROOT"))
	if wsRoot == "" {
		wsRoot = "/srv/kiki2/workspaces"
	}
	ex := &memory.Executor{
		Store:         s.Store,
		UserID:        user.ID,
		Phone:         user.PhoneE164,
		User:          user,
		WorkspaceID:   user.WorkspaceID,
		WorkspaceRoot: wsRoot,
	}
	stripped, n, err := memory.ParseAndApplyFallbackOps(ctx, ex, opsText)
	if err == nil {
		opsApplied = n
		cleaned = memory.StripInternalMarkers(stripped)
	} else {
		cleaned = memory.StripInternalMarkers(opsText)
	}
	cleaned = strings.TrimSpace(cleaned)

	waBody := strings.TrimSpace(memory.StripInternalMarkers(strings.TrimSpace(waText)))
	if waBody == "" || user.PhoneE164 == "" {
		return opsApplied, nil, cleaned
	}
	pending = s.queuePendingWA(ctx, user, waBody)
	return opsApplied, pending, cleaned
}

func trimPreview(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
