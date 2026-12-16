package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/queue"
	"github.com/njourou/kiki2/internal/recharge"
	"github.com/njourou/kiki2/internal/relayflow"
	"github.com/njourou/kiki2/internal/store"
	"github.com/njourou/kiki2/internal/workspace"
	"github.com/redis/go-redis/v9"
)

// Server is the WhatsApp-facing control plane entry.
type Server struct {
	Addr         string
	Store        store.UsersAndMemory
	Queue        queue.Lane
	Outbox       outbox.Bus
	Workspaces   *workspace.Manager
	Adapter      Adapter
	OwnerPhone   string
	Recharge     *recharge.Flow
	Relay        *relayflow.Flow
	MpesaCBToken string
	Mux          *http.ServeMux
	dashHub      *dashHub
}

func (s *Server) routes() http.Handler {
	mux := s.Mux
	if mux == nil {
		mux = http.NewServeMux()
	}
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/v1/inbound", s.handleHTTPInbound)
	mux.HandleFunc("/v1/sent", s.handleSent)
	mux.HandleFunc("/v1/relay-open", s.handleRelayOpen)
	mux.HandleFunc("/v1/mpesa/callback/", s.handleMpesaCallback)
	mux.HandleFunc("/v1/mpesa/callback", s.handleMpesaCallback)
	mux.HandleFunc("/dashboard", s.handleDashboard)
	mux.HandleFunc("/dashboard/", s.handleDashboard)
	mux.HandleFunc("/dashboard/api/chats", s.handleDashboardChats)
	mux.HandleFunc("/dashboard/api/messages", s.handleDashboardMessages)
	mux.HandleFunc("/dashboard/api/media", s.handleDashboardMedia)
	mux.HandleFunc("/dashboard/api/events", s.handleDashboardEvents)
	mux.HandleFunc("/dashboard/api/session", s.handleDashboardSession)
	mux.HandleFunc("/dashboard/api/session/chat", s.handleDashboardSessionChat)
	mux.HandleFunc("/dashboard/api/session/wa-pending", s.handleDashboardWAPending)
	mux.HandleFunc("/dashboard/api/session/wa-approve", s.handleDashboardWAApprove)
	mux.HandleFunc("/dashboard/api/session/wa-discard", s.handleDashboardWADiscard)
	return mux
}

// handleRelayOpen reports whether a phone has an open awaiting_reply relay slot
// (so the WA bridge can accept their inbound replies without permanent allowlisting).
func (s *Server) handleRelayOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	phone := strings.TrimSpace(r.URL.Query().Get("phone"))
	open := false
	if phone != "" && s.Store != nil {
		if _, err := s.Store.OpenRelayForRecipient(r.Context(), phone); err == nil {
			open = true
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"open": open})
}

type inboundBody struct {
	Phone         string `json:"phone"`
	ProviderMsgID string `json:"provider_msg_id"`
	Body          string `json:"body"`
}

func (s *Server) handleHTTPInbound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in inboundBody
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if err := s.Accept(r.Context(), InboundMessage{
		Phone: in.Phone, ProviderMsgID: in.ProviderMsgID, Body: in.Body, ReceivedAt: time.Now().UTC(),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"status":"accepted"}`))
}

func (s *Server) handleSent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.Outbox == nil {
		http.Error(w, "outbox unavailable", http.StatusServiceUnavailable)
		return
	}
	msgs, err := s.Outbox.RecentSent(r.Context(), 50)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	phone := strings.TrimSpace(r.URL.Query().Get("phone"))
	if phone != "" {
		filtered := msgs[:0]
		for _, m := range msgs {
			if m.Phone == phone {
				filtered = append(filtered, m)
			}
		}
		msgs = filtered
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msgs)
}

// Accept identifies the user and enqueues work. Stateless — safe across restarts.
// If this phone has an open relay slot and the message is related to that outbound,
// the original sender is notified; unrelated chat still goes to the worker only.
func (s *Server) Accept(ctx context.Context, msg InboundMessage) error {
	phone := strings.TrimSpace(msg.Phone)
	if phone == "" || strings.TrimSpace(msg.Body) == "" {
		return ErrInvalidInbound
	}

	if !store.IsGroupPhone(phone) {
		s.maybeRelayNotify(ctx, phone, msg.Body)
	}

	var user store.User
	var err error
	if store.IsGroupPhone(phone) {
		g, gerr := s.Store.GetLegacyGroupByPhone(ctx, phone)
		if gerr != nil {
			return ErrInvalidInbound
		}
		user, err = s.Store.UpsertGroupUser(ctx, g.JID, g.Slug, g.DisplayName)
	} else {
		role := "user"
		if s.OwnerPhone != "" && phone == s.OwnerPhone {
			role = "owner"
		}
		user, err = s.Store.UpsertUserByPhone(ctx, phone, "", role)
	}
	if err != nil {
		return err
	}
	if _, err := s.Workspaces.Ensure(user.WorkspaceID, user.DisplayName); err != nil {
		return err
	}
	if s.Recharge != nil && !store.IsGroupPhone(phone) {
		handled, herr := s.Recharge.Handle(ctx, user, msg.Body)
		if herr != nil {
			log.Printf("recharge handle: %v", herr)
		}
		if handled {
			return nil
		}
	}
	if s.Relay != nil && !store.IsGroupPhone(phone) {
		handled, herr := s.Relay.Handle(ctx, user, msg.Body)
		if herr != nil {
			log.Printf("relay handle: %v", herr)
		}
		if handled {
			_ = s.Store.AppendMessage(ctx, user.ID, "in", msg.ProviderMsgID, msg.Body)
			return nil
		}
	}
	cancel := looksLikeCancel(msg.Body)
	_, err = s.Queue.Enqueue(ctx, queue.Inbound{
		UserID:        user.ID,
		Phone:         phone,
		ProviderMsgID: msg.ProviderMsgID,
		Body:          msg.Body,
		ReceivedAt:    msg.ReceivedAt,
		CancelJob:     cancel,
	})
	return err
}

func (s *Server) handleMpesaCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.MpesaCBToken != "" {
		tok := strings.TrimPrefix(r.URL.Path, "/v1/mpesa/callback/")
		tok = strings.Trim(tok, "/")
		if q := r.URL.Query().Get("token"); q != "" {
			tok = q
		}
		if tok != s.MpesaCBToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	// Always ACK Daraja quickly.
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Accepted"}`))

	go s.processMpesaCallback(body)
}

func (s *Server) processMpesaCallback(body map[string]any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cb, _ := body["Body"].(map[string]any)
	if cb == nil {
		return
	}
	stk, _ := cb["stkCallback"].(map[string]any)
	if stk == nil {
		return
	}
	checkout := fmt.Sprint(stk["CheckoutRequestID"])
	if checkout == "" || checkout == "<nil>" {
		return
	}
	resultCode := 1
	switch v := stk["ResultCode"].(type) {
	case float64:
		resultCode = int(v)
	case int:
		resultCode = v
	case string:
		fmt.Sscanf(v, "%d", &resultCode)
	}
	resultDesc := fmt.Sprint(stk["ResultDesc"])
	receipt, amount := "", 0
	if meta, ok := stk["CallbackMetadata"].(map[string]any); ok {
		items, _ := meta["Item"].([]any)
		for _, raw := range items {
			it, _ := raw.(map[string]any)
			switch fmt.Sprint(it["Name"]) {
			case "MpesaReceiptNumber":
				receipt = strings.TrimSpace(fmt.Sprint(it["Value"]))
				if receipt == "<nil>" {
					receipt = ""
				}
			case "Amount":
				switch v := it["Value"].(type) {
				case float64:
					amount = int(v)
				case string:
					fmt.Sscanf(v, "%d", &amount)
				}
			}
		}
	}
	status, _, userID, chatPhone, _, err := s.Store.FinalizeMpesaPayment(ctx, checkout, resultCode, resultDesc, receipt, amount)
	if err != nil {
		log.Printf("mpesa finalize: %v", err)
		return
	}
	if status != "credited" || chatPhone == "" {
		if status == "failed" && chatPhone != "" && s.Outbox != nil {
			_ = s.Outbox.Enqueue(ctx, outbox.Message{
				UserID: userID, Phone: chatPhone,
				Body: "Payment didn't complete. Reply *1* to try again — no charge if you cancelled.",
			})
		}
		return
	}
	if receipt == "" {
		if r, amt, rerr := s.Store.MpesaReceipt(ctx, checkout); rerr == nil {
			receipt = strings.TrimSpace(r)
			if amount <= 0 {
				amount = amt
			}
		}
	}
	msg := "Asante! Payment received ✅"
	if amount > 0 {
		msg += fmt.Sprintf("\nAmount: *KSh %d*", amount)
	}
	if receipt != "" {
		msg += fmt.Sprintf("\nReceipt: *%s*", receipt)
	}
	msg += "\nTop-up ready — you're good to continue 🙂"
	_ = s.Store.AppendMessage(ctx, userID, "out", "", msg)
	if s.Outbox != nil {
		_ = s.Outbox.Enqueue(ctx, outbox.Message{UserID: userID, Phone: chatPhone, Body: msg})
	}
}

func (s *Server) maybeRelayNotify(ctx context.Context, phone, body string) {
	slot, err := s.Store.OpenRelayForRecipient(ctx, phone)
	if err != nil {
		return
	}
	if !store.RelayRelated(slot.OutboundBody, body) {
		return
	}
	_ = s.Store.RecordRelayReply(ctx, slot.ID, body)
	label := strings.TrimSpace(slot.ContactLabel)
	if label == "" {
		label = phone
	}
	notify := fmt.Sprintf("Update from %s:\n%s", label, strings.TrimSpace(body))
	to := strings.TrimSpace(slot.SenderPhone)
	if to == "" {
		return
	}
	_ = s.Store.AppendMessage(ctx, slot.SenderUserID, "out", "", notify)
	if s.Outbox == nil {
		return
	}
	if err := s.Outbox.Enqueue(ctx, outbox.Message{
		UserID: slot.SenderUserID,
		Phone:  to,
		Body:   notify,
	}); err != nil {
		log.Printf("relay notify to %s failed: %v", to, err)
	}
}

func looksLikeCancel(body string) bool {
	b := strings.ToLower(strings.TrimSpace(body))
	if b == "stop" || b == "cancel" || b == "never mind" {
		return true
	}
	return strings.HasPrefix(b, "stop ") ||
		strings.HasPrefix(b, "stop,") ||
		strings.HasPrefix(b, "stop.") ||
		strings.HasPrefix(b, "cancel ") ||
		strings.HasPrefix(b, "cancel,") ||
		strings.Contains(b, "do this instead") ||
		strings.HasPrefix(b, "never mind")
}

var ErrInvalidInbound = errInvalidInbound{}

type errInvalidInbound struct{}

func (errInvalidInbound) Error() string { return "invalid inbound message" }

func (s *Server) ListenAndServe(ctx context.Context) error {
	srv := &http.Server{Addr: s.Addr, Handler: s.routes()}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	s.startDashboardWatcher(ctx)
	if s.Adapter != nil {
		go func() {
			err := s.Adapter.Start(ctx, func(m InboundMessage) error {
				return s.Accept(context.Background(), m)
			})
			if err != nil && ctx.Err() == nil {
				log.Printf("adapter stopped: %v", err)
			}
		}()
	}
	if s.Outbox != nil && s.Adapter != nil {
		go s.flushOutbox(ctx)
	}
	log.Printf("kiki2-gateway listening on %s adapter=%s", s.Addr, adapterName(s.Adapter))
	err := srv.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func (s *Server) flushOutbox(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		msg, err := s.Outbox.BlockingClaim(ctx, 3*time.Second)
		if err != nil {
			if errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			log.Printf("outbox claim: %v", err)
			time.Sleep(time.Second)
			continue
		}
		if err := s.Adapter.Send(ctx, msg.Phone, msg.Body); err != nil {
			log.Printf("outbound send to %s failed: %v", msg.Phone, err)
			// re-queue once
			_ = s.Outbox.Enqueue(ctx, msg)
			time.Sleep(time.Second)
			continue
		}
		_ = s.Outbox.RecordSent(ctx, msg)
	}
}

func adapterName(a Adapter) string {
	if a == nil {
		return "http-only"
	}
	return a.Name()
}
