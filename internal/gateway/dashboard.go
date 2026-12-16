package gateway

import (
	_ "embed"
	"crypto/subtle"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/store"
)

//go:embed dashboard.html
var dashboardHTML string

var (
	reSavedAt  = regexp.MustCompile(`(?i)Saved at (/workspace/[^\s\]"'<>]+)`)
	reMedia    = regexp.MustCompile(`(?i)MEDIA:\s*(?:["'\x60*_]+)?(/workspace/[^\s"'<>\x60]+)`)
	reBracket  = regexp.MustCompile(`(?is)\[User sent a[^\]]*\]`)
	reMediaTok = regexp.MustCompile(`(?i)(?:["'\x60*_]){0,3}MEDIA:\s*(?:["'\x60])?[^\s"'<>\x60]*(?:["'\x60])?(?:[*_]){0,3}`)
)

func extractWorkspacePaths(body string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimRight(p, ".,;:!?)*_]")
		if !strings.HasPrefix(p, "/workspace/") || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, m := range reSavedAt.FindAllStringSubmatch(body, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range reMedia.FindAllStringSubmatch(body, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	return out
}

func displayBody(body string) string {
	s := reBracket.ReplaceAllString(body, "")
	s = reMediaTok.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

func isImagePath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func chatPreview(body, dir string) string {
	paths := extractWorkspacePaths(body)
	text := displayBody(body)
	if text == "" && len(paths) > 0 {
		nImg := 0
		for _, p := range paths {
			if isImagePath(p) {
				nImg++
			}
		}
		if nImg > 0 {
			if nImg == 1 {
				text = "📷 image"
			} else {
				text = "📷 " + strconv.Itoa(nImg) + " images"
			}
		} else {
			text = "📎 attachment"
		}
	}
	if len(text) > 120 {
		text = text[:120] + "…"
	}
	_ = dir
	return text
}

// resolveDashboardMedia maps /workspace/... into the user's on-disk workspace file.
func (s *Server) resolveDashboardMedia(user store.User, wsPath string) (abs string, mime string, errMsg string) {
	wsPath = strings.TrimSpace(wsPath)
	if !strings.HasPrefix(wsPath, "/workspace/") || strings.Contains(wsPath, "\x00") {
		return "", "", "bad_path"
	}
	rel := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(wsPath, "/workspace/")))
	if rel == "." || rel == "" || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", "", "traversal"
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == ".." {
			return "", "", "traversal"
		}
	}
	if s.Workspaces == nil || s.Workspaces.Root == "" {
		return "", "", "no_workspaces"
	}
	root, err := filepath.Abs(s.Workspaces.Root)
	if err != nil {
		return "", "", "bad_root"
	}
	wsID := strings.TrimSpace(user.WorkspaceID)
	if wsID == "" {
		return "", "", "no_workspace_id"
	}
	wsRoot := filepath.Join(root, wsID)
	abs = filepath.Join(wsRoot, rel)
	absClean, err := filepath.Abs(abs)
	if err != nil || !strings.HasPrefix(absClean, wsRoot+string(os.PathSeparator)) && absClean != wsRoot {
		return "", "", "outside"
	}
	st, err := os.Lstat(absClean)
	if err != nil {
		return "", "", "missing"
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return "", "", "not_file"
	}
	ext := strings.ToLower(filepath.Ext(absClean))
	switch ext {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".png":
		mime = "image/png"
	case ".webp":
		mime = "image/webp"
	case ".gif":
		mime = "image/gif"
	case ".mp4":
		mime = "video/mp4"
	case ".pdf":
		mime = "application/pdf"
	default:
		mime = "application/octet-stream"
	}
	return absClean, mime, ""
}

func (s *Server) dashboardToken() string {
	return strings.TrimSpace(os.Getenv("KIKI2_DASHBOARD_TOKEN"))
}

func (s *Server) dashboardAuthorized(r *http.Request) bool {
	want := s.dashboardToken()
	if want == "" {
		return false
	}
	got := strings.TrimSpace(r.Header.Get("X-Dashboard-Token"))
	if got == "" {
		if a := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(a), "bearer ") {
			got = strings.TrimSpace(a[7:])
		}
	}
	if got == "" {
		got = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if got == "" {
		if c, err := r.Cookie("kiki2_dash"); err == nil {
			got = strings.TrimSpace(c.Value)
		}
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (s *Server) requireDashboard(w http.ResponseWriter, r *http.Request) bool {
	if s.dashboardAuthorized(r) {
		return true
	}
	if s.dashboardToken() == "" {
		http.Error(w, "dashboard disabled (set KIKI2_DASHBOARD_TOKEN)", http.StatusServiceUnavailable)
		return false
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
	return false
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	// Persist token in a cookie so subsequent API fetches work without query string.
	if tok := s.dashboardToken(); tok != "" {
		secure := strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") || r.TLS != nil
		http.SetCookie(w, &http.Cookie{
			Name:     "kiki2_dash",
			Value:    tok,
			Path:     "/dashboard",
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   86400 * 14,
		})
	}
	// Next.js inbox is the UI. Keep this route as auth bootstrap + cookie mint.
	nextURL := "/"
	if r.URL.RawQuery != "" {
		// Drop token from the redirect URL.
		q := r.URL.Query()
		q.Del("token")
		if enc := q.Encode(); enc != "" {
			nextURL = "/?" + enc
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, nextURL, http.StatusFound)
}

func (s *Server) handleDashboardChats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	q := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	chats, err := s.Store.ListChats(r.Context(), q, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type row struct {
		UserID    string `json:"user_id"`
		Phone     string `json:"phone"`
		Name      string `json:"name"`
		Role      string `json:"role"`
		IsGroup   bool   `json:"is_group"`
		LastDir   string `json:"last_dir"`
		LastBody  string `json:"last_body"`
		LastAt    string `json:"last_at"`
		MsgCount  int64  `json:"msg_count"`
		Label     string `json:"label"`
	}
	out := make([]row, 0, len(chats))
	for _, c := range chats {
		label := strings.TrimSpace(c.DisplayName)
		if label == "" {
			label = c.PhoneE164
		}
		out = append(out, row{
			UserID: c.UserID, Phone: c.PhoneE164, Name: c.DisplayName, Role: c.Role,
			IsGroup: c.IsGroup, LastDir: c.LastDir, LastBody: chatPreview(c.LastBody, c.LastDir),
			LastAt: c.LastAt.In(time.FixedZone("EAT", 3*3600)).Format("02 Jan 15:04"),
			MsgCount: c.MsgCount, Label: label,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"chats": out})
}

func (s *Server) handleDashboardMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	phone := r.URL.Query().Get("phone")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var before *time.Time
	if b := strings.TrimSpace(r.URL.Query().Get("before")); b != "" {
		if t, err := time.Parse(time.RFC3339Nano, b); err == nil {
			before = &t
		} else if t, err := time.Parse(time.RFC3339, b); err == nil {
			before = &t
		}
	}
	user, msgs, err := s.Store.MessagesByPhone(r.Context(), phone, limit, before)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	type mediaRef struct {
		Path string `json:"path"`
		URL  string `json:"url"`
		Kind string `json:"kind"` // image|video|file
	}
	type msg struct {
		ID        string     `json:"id"`
		Direction string     `json:"direction"`
		Body      string     `json:"body"`
		At        string     `json:"at"`
		AtISO     string     `json:"at_iso"`
		Media     []mediaRef `json:"media"`
	}
	out := make([]msg, 0, len(msgs))
	eat := time.FixedZone("EAT", 3*3600)
	phoneQ := url.QueryEscape(user.PhoneE164)
	for _, m := range msgs {
		paths := extractWorkspacePaths(m.Body)
		var media []mediaRef
		for _, p := range paths {
			kind := "file"
			if isImagePath(p) {
				kind = "image"
			} else if strings.EqualFold(filepath.Ext(p), ".mp4") {
				kind = "video"
			}
			media = append(media, mediaRef{
				Path: p,
				Kind: kind,
				URL:  "/dashboard/api/media?phone=" + phoneQ + "&path=" + url.QueryEscape(p),
			})
		}
		out = append(out, msg{
			ID: m.ID, Direction: m.Direction, Body: displayBody(m.Body),
			At: m.CreatedAt.In(eat).Format("02 Jan 15:04:05"), AtISO: m.CreatedAt.UTC().Format(time.RFC3339Nano),
			Media: media,
		})
	}
	name := strings.TrimSpace(user.DisplayName)
	if name == "" {
		name = user.PhoneE164
	}
	w.Header().Set("Content-Type", "application/json")
	sid := hermesSessionID(user)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"user": map[string]any{
			"id": user.ID, "phone": user.PhoneE164, "name": name, "role": user.Role,
			"label": html.EscapeString(name),
			"workspace_id": user.WorkspaceID,
			"session_id":   sid,
		},
		"messages": out,
	})
}

func (s *Server) handleDashboardMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	phone := r.URL.Query().Get("phone")
	wsPath := r.URL.Query().Get("path")
	user, err := s.Store.GetUserByPhone(r.Context(), store.ResolveChatPhone(phone))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	abs, mime, why := s.resolveDashboardMedia(user, wsPath)
	if why != "" {
		http.Error(w, why, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeFile(w, r, abs)
}