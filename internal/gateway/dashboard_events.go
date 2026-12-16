package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

// dashHub fans out inbox invalidate events to SSE clients.
type dashHub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func newDashHub() *dashHub {
	return &dashHub{clients: map[chan []byte]struct{}{}}
}

func (h *dashHub) subscribe() chan []byte {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *dashHub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

func (h *dashHub) broadcast(payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- payload:
		default:
		}
	}
}

func (s *Server) ensureDashHub() *dashHub {
	if s.dashHub == nil {
		s.dashHub = newDashHub()
	}
	return s.dashHub
}

// startDashboardWatcher polls newest message time and pushes invalidate events.
func (s *Server) startDashboardWatcher(ctx context.Context) {
	if s.Store == nil {
		return
	}
	hub := s.ensureDashHub()
	var last string
	ticker := time.NewTicker(2 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				stamp, err := s.Store.LatestMessageStamp(ctx)
				if err != nil {
					continue
				}
				if stamp == "" || stamp == last {
					continue
				}
				last = stamp
				payload, _ := json.Marshal(map[string]any{
					"type":  "invalidate",
					"scope": "inbox",
					"at":    stamp,
				})
				hub.broadcast(payload)
			}
		}
	}()
	log.Printf("dashboard: live events watcher on")
}

func (s *Server) handleDashboardEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireDashboard(w, r) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher.Flush()

	hub := s.ensureDashHub()
	ch := hub.subscribe()
	defer hub.unsubscribe(ch)

	_, _ = fmt.Fprintf(w, "event: hello\ndata: {\"type\":\"hello\"}\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case payload, ok := <-ch:
			if !ok {
				return
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		}
	}
}
