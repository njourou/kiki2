package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/store"
	"github.com/redis/go-redis/v9"
)

// opsWAPending is a WhatsApp draft from Talk-to-Kiki waiting for operator approval.
type opsWAPending struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Phone     string `json:"phone"`
	Body      string `json:"body"`
	Preview   string `json:"preview"`
	CreatedAt string `json:"created_at"`
}

var (
	opsPendingMu   sync.Mutex
	opsPendingMem  = map[string][]opsWAPending{} // userID -> drafts (fallback if Redis unavailable)
	opsPendingTTL  = 24 * time.Hour
)

func (s *Server) pendingRedis() (*redis.Client, string) {
	rb, ok := s.Outbox.(*outbox.RedisBus)
	if !ok || rb == nil || rb.RDB == nil {
		return nil, ""
	}
	prefix := rb.Prefix
	if prefix == "" {
		prefix = "kiki2:"
	}
	return rb.RDB, prefix + "ops:wa_pending:"
}

func (s *Server) loadPending(ctx context.Context, userID string) []opsWAPending {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	if rdb, prefix := s.pendingRedis(); rdb != nil {
		raw, err := rdb.Get(ctx, prefix+userID).Bytes()
		if err == redis.Nil || len(raw) == 0 {
			return nil
		}
		if err != nil {
			return nil
		}
		var list []opsWAPending
		if json.Unmarshal(raw, &list) != nil {
			return nil
		}
		return list
	}
	opsPendingMu.Lock()
	defer opsPendingMu.Unlock()
	out := append([]opsWAPending(nil), opsPendingMem[userID]...)
	return out
}

func (s *Server) savePending(ctx context.Context, userID string, list []opsWAPending) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return
	}
	if list == nil {
		list = []opsWAPending{}
	}
	if rdb, prefix := s.pendingRedis(); rdb != nil {
		raw, _ := json.Marshal(list)
		_ = rdb.Set(ctx, prefix+userID, raw, opsPendingTTL).Err()
		return
	}
	opsPendingMu.Lock()
	defer opsPendingMu.Unlock()
	if len(list) == 0 {
		delete(opsPendingMem, userID)
		return
	}
	opsPendingMem[userID] = append([]opsWAPending(nil), list...)
}

func (s *Server) queuePendingWA(ctx context.Context, user store.User, body string) *opsWAPending {
	body = strings.TrimSpace(body)
	if body == "" || user.ID == "" {
		return nil
	}
	draft := opsWAPending{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		UserID:    user.ID,
		Phone:     user.PhoneE164,
		Body:      body,
		Preview:   trimPreview(displayBody(body), 220),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	list := s.loadPending(ctx, user.ID)
	list = append(list, draft)
	// Cap queue so ops talk can't pile up forever.
	if len(list) > 20 {
		list = list[len(list)-20:]
	}
	s.savePending(ctx, user.ID, list)
	return &draft
}

func (s *Server) takePending(ctx context.Context, userID, id string, all bool) []opsWAPending {
	list := s.loadPending(ctx, userID)
	if len(list) == 0 {
		return nil
	}
	if all {
		s.savePending(ctx, userID, nil)
		return list
	}
	id = strings.TrimSpace(id)
	var taken []opsWAPending
	var keep []opsWAPending
	for _, d := range list {
		if d.ID == id {
			taken = append(taken, d)
			continue
		}
		keep = append(keep, d)
	}
	s.savePending(ctx, userID, keep)
	return taken
}

func (s *Server) deliverPendingWA(ctx context.Context, user store.User, body string) error {
	body = strings.TrimSpace(body)
	if body == "" || user.PhoneE164 == "" || s.Outbox == nil {
		return fmt.Errorf("nothing to send")
	}
	_ = s.Store.AppendMessage(ctx, user.ID, "out", "", body)
	return s.Outbox.Enqueue(ctx, outbox.Message{
		UserID: user.ID,
		Phone:  user.PhoneE164,
		Body:   body,
	})
}

type waPendingActionBody struct {
	Phone string `json:"phone"`
	ID    string `json:"id"`
	Body  string `json:"body"` // optional edit on approve
	All   bool   `json:"all"`
}

func (s *Server) handleDashboardWAPending(w http.ResponseWriter, r *http.Request) {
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
	list := s.loadPending(r.Context(), user.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"phone":   user.PhoneE164,
		"pending": list,
		"count":   len(list),
	})
}

func (s *Server) handleDashboardWAApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	var in waPendingActionBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	phone := strings.TrimSpace(in.Phone)
	if phone == "" {
		http.Error(w, "phone required", http.StatusBadRequest)
		return
	}
	user, err := s.Store.GetUserByPhone(r.Context(), store.ResolveChatPhone(phone))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !in.All && strings.TrimSpace(in.ID) == "" {
		http.Error(w, "id or all required", http.StatusBadRequest)
		return
	}
	taken := s.takePending(r.Context(), user.ID, in.ID, in.All)
	if len(taken) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	sent := 0
	var last string
	for i, d := range taken {
		body := d.Body
		if !in.All && i == 0 && strings.TrimSpace(in.Body) != "" {
			body = strings.TrimSpace(in.Body)
		}
		if err := s.deliverPendingWA(r.Context(), user, body); err != nil {
			continue
		}
		sent++
		last = body
	}
	remaining := s.loadPending(r.Context(), user.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":               true,
		"whatsapp_sent":    sent > 0,
		"sent_count":       sent,
		"whatsapp_preview": trimPreview(displayBody(last), 180),
		"pending":          remaining,
		"count":            len(remaining),
	})
}

func (s *Server) handleDashboardWADiscard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	var in waPendingActionBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	phone := strings.TrimSpace(in.Phone)
	if phone == "" {
		http.Error(w, "phone required", http.StatusBadRequest)
		return
	}
	user, err := s.Store.GetUserByPhone(r.Context(), store.ResolveChatPhone(phone))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !in.All && strings.TrimSpace(in.ID) == "" {
		http.Error(w, "id or all required", http.StatusBadRequest)
		return
	}
	_ = s.takePending(r.Context(), user.ID, in.ID, in.All)
	remaining := s.loadPending(r.Context(), user.ID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"pending": remaining,
		"count":   len(remaining),
	})
}
