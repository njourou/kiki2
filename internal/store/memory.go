package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type legacyEntry struct {
	Name     string
	Username string
	Acked    bool
}

type memGroup struct {
	JID, Slug, DisplayName, Prompt, Memory string
	Acked                                  bool
}

// MemoryStore is an in-process Store for tests and offline smoke runs.
type memCredits struct {
	Balance  int64
	PackSize int
	PackUsed int
}

type MemoryStore struct {
	mu        sync.Mutex
	users     map[string]User // phone -> user
	byID      map[string]User
	msgs      map[string][]Message
	notes     map[string][]WorkingNote
	memories  map[string][]Memory
	profiles  map[string]UserProfile
	usage     map[string]UsageDay
	legacy    map[string]legacyEntry // phone -> roster
	groups    map[string]memGroup    // jid -> group
	credits   map[string]memCredits
	reminders []Reminder
	seq       int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:    map[string]User{},
		byID:     map[string]User{},
		msgs:     map[string][]Message{},
		notes:    map[string][]WorkingNote{},
		memories: map[string][]Memory{},
		profiles: map[string]UserProfile{},
		usage:    map[string]UsageDay{},
		legacy:   map[string]legacyEntry{},
		groups:   map[string]memGroup{},
		credits:  map[string]memCredits{},
	}
}

func (m *MemoryStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s%d", prefix, m.seq)
}

func (m *MemoryStore) UpsertUserByPhone(_ context.Context, phone, displayName, role string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return User{}, fmt.Errorf("store: phone required")
	}
	if role == "" {
		role = "user"
	}
	if u, ok := m.users[phone]; ok {
		if displayName != "" {
			u.DisplayName = displayName
			m.users[phone] = u
			m.byID[u.ID] = u
		}
		return u, nil
	}
	u := User{
		ID:                m.nextID("usr"),
		PhoneE164:         phone,
		DisplayName:       displayName,
		Role:              role,
		Status:            "active",
		WorkspaceID:       workspaceIDFromPhone(phone),
		DailyBudget:       0,
		FreeMessagesTotal: 20,
		FreeMessagesUsed:  0,
	}
	m.users[phone] = u
	m.byID[u.ID] = u
	return u, nil
}

func (m *MemoryStore) GetUserByPhone(_ context.Context, phone string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[phone]
	if !ok {
		return User{}, fmt.Errorf("store: user not found")
	}
	return u, nil
}

func (m *MemoryStore) GetUserByID(_ context.Context, id string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID[id]
	if !ok {
		return User{}, fmt.Errorf("store: user not found")
	}
	return u, nil
}

func (m *MemoryStore) AppendMessage(_ context.Context, userID, direction, providerMsgID, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.msgs[userID]
	if providerMsgID != "" {
		for _, existing := range list {
			if existing.ProviderMsgID == providerMsgID {
				return nil
			}
		}
	}
	list = append(list, Message{
		ID: m.nextID("msg"), UserID: userID, Direction: direction,
		ProviderMsgID: providerMsgID, Body: body, CreatedAt: time.Now().UTC(),
	})
	m.msgs[userID] = list
	return nil
}

func (m *MemoryStore) RecentMessages(_ context.Context, userID string, limit int) ([]Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.msgs[userID]
	if limit <= 0 {
		limit = 20
	}
	if len(list) > limit {
		list = list[len(list)-limit:]
	}
	out := make([]Message, len(list))
	copy(out, list)
	return out, nil
}

func (m *MemoryStore) OpenWorkingNotes(_ context.Context, userID string) ([]WorkingNote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []WorkingNote
	for _, n := range m.notes[userID] {
		if n.Status == "open" {
			out = append(out, n)
		}
	}
	return out, nil
}

func (m *MemoryStore) UpsertWorkingNote(_ context.Context, userID, kind, content string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if kind == "" {
		kind = "open_task"
	}
	m.notes[userID] = append(m.notes[userID], WorkingNote{
		ID: m.nextID("note"), UserID: userID, Kind: kind, Content: content, Status: "open",
	})
	return nil
}

func (m *MemoryStore) CompleteWorkingNote(_ context.Context, userID, noteID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.notes[userID]
	for i, n := range list {
		if n.ID == noteID && n.Status == "open" {
			list[i].Status = "done"
			m.notes[userID] = list
			return nil
		}
	}
	return nil
}

func (m *MemoryStore) CompleteWorkingNoteByContent(_ context.Context, userID, contentSubstr string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub := strings.ToLower(contentSubstr)
	list := m.notes[userID]
	for i, n := range list {
		if n.Status == "open" && strings.Contains(strings.ToLower(n.Content), sub) {
			list[i].Status = "done"
		}
	}
	m.notes[userID] = list
	return nil
}

func (m *MemoryStore) AddMemory(_ context.Context, userID, kind, content string, _ []float32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if kind == "" {
		kind = "fact"
	}
	m.memories[userID] = append(m.memories[userID], Memory{
		ID: m.nextID("mem"), UserID: userID, Kind: kind, Content: content, CreatedAt: time.Now().UTC(),
	})
	return nil
}

func (m *MemoryStore) SearchMemories(_ context.Context, userID, query string, _ []float32, limit int) ([]Memory, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 8
	}
	q := strings.ToLower(query)
	var out []Memory
	for _, mem := range m.memories[userID] {
		if q == "" || strings.Contains(strings.ToLower(mem.Content), q) {
			out = append(out, mem)
			if len(out) >= limit {
				break
			}
		}
	}
	// If query had no hits, return most recent (recency fallback).
	if len(out) == 0 && q != "" {
		list := m.memories[userID]
		start := 0
		if len(list) > limit {
			start = len(list) - limit
		}
		out = append(out, list[start:]...)
	}
	return out, nil
}

func (m *MemoryStore) UsageToday(_ context.Context, userID string) (UsageDay, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.usage[userID], nil
}

func (m *MemoryStore) AddUsage(_ context.Context, userID string, prompt, completion, loops, inN, outN int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.usage[userID]
	u.PromptTokens += int64(prompt)
	u.CompletionTokens += int64(completion)
	u.ToolLoops += loops
	u.MessagesIn += inN
	u.MessagesOut += outN
	m.usage[userID] = u
	return nil
}

func (m *MemoryStore) SetUsage(userID string, u UsageDay) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage[userID] = u
}

func (m *MemoryStore) SetDailyBudget(_ context.Context, userID string, budget int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u, ok := m.byID[userID]; ok {
		u.DailyBudget = budget
		m.byID[userID] = u
		m.users[u.PhoneE164] = u
	}
	return nil
}

func (m *MemoryStore) AllNotes(userID string) []WorkingNote {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]WorkingNote, len(m.notes[userID]))
	copy(out, m.notes[userID])
	return out
}

func (m *MemoryStore) AllMemories(userID string) []Memory {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Memory, len(m.memories[userID]))
	copy(out, m.memories[userID])
	return out
}

func (m *MemoryStore) UpsertLegacyRoster(_ context.Context, phone, name, username, source string) error {
	_ = source
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return fmt.Errorf("store: invalid legacy phone")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.legacy[phone]
	if name != "" {
		e.Name = strings.TrimSpace(name)
	}
	if username != "" {
		e.Username = strings.TrimSpace(username)
	}
	m.legacy[phone] = e
	return nil
}

func (m *MemoryStore) LegacyFreshStart(_ context.Context, phone string) (string, bool, error) {
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return "", false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.legacy[phone]
	if !ok {
		return "", false, nil
	}
	return e.Name, !e.Acked, nil
}

func (m *MemoryStore) MarkFreshStartAck(_ context.Context, phone string) error {
	phone = NormalizePhoneE164(phone)
	if phone == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.legacy[phone]
	if !ok {
		return nil
	}
	e.Acked = true
	m.legacy[phone] = e
	return nil
}

func (m *MemoryStore) UpsertLegacyGroup(_ context.Context, jid, slug, displayName, prompt, memory, source string) error {
	_ = source
	jid = strings.TrimSpace(jid)
	if !strings.HasSuffix(jid, "@g.us") {
		jid += "@g.us"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups[jid] = memGroup{JID: jid, Slug: slug, DisplayName: displayName, Prompt: prompt, Memory: memory}
	return nil
}

func (m *MemoryStore) UpsertGroupUser(_ context.Context, jid, slug, displayName string) (User, error) {
	phone := GroupPhoneFromJID(jid)
	if phone == "" || slug == "" {
		return User{}, fmt.Errorf("store: invalid group user")
	}
	if displayName == "" {
		displayName = slug
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if u, ok := m.users[phone]; ok {
		u.DisplayName = displayName
		u.WorkspaceID = "g_" + slug
		m.users[phone] = u
		m.byID[u.ID] = u
		return u, nil
	}
	u := User{
		ID: m.nextID("usr"), PhoneE164: phone, DisplayName: displayName,
		Role: "user", Status: "active", WorkspaceID: "g_" + slug, DailyBudget: -1,
	}
	m.users[phone] = u
	m.byID[u.ID] = u
	return u, nil
}

func (m *MemoryStore) GetLegacyGroupByPhone(_ context.Context, phone string) (LegacyGroup, error) {
	if !IsGroupPhone(phone) {
		return LegacyGroup{}, fmt.Errorf("store: not a group phone")
	}
	digits := strings.TrimPrefix(phone, GroupPhonePrefix)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, g := range m.groups {
		if digitsOnly(g.JID) == digits {
			return LegacyGroup{
				JID: g.JID, Slug: g.Slug, DisplayName: g.DisplayName,
				PromptText: g.Prompt, MemoryText: g.Memory, NeedsAck: !g.Acked,
			}, nil
		}
	}
	return LegacyGroup{}, fmt.Errorf("store: group not found")
}

func (m *MemoryStore) MarkGroupFreshStartAck(_ context.Context, phone string) error {
	if !IsGroupPhone(phone) {
		return nil
	}
	digits := strings.TrimPrefix(phone, GroupPhonePrefix)
	m.mu.Lock()
	defer m.mu.Unlock()
	for jid, g := range m.groups {
		if digitsOnly(g.JID) == digits {
			g.Acked = true
			m.groups[jid] = g
			return nil
		}
	}
	return nil
}

func (m *MemoryStore) GetProfile(_ context.Context, userID string) (UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.profiles[userID]; ok {
		return p, nil
	}
	return UserProfile{UserID: userID}, nil
}

func (m *MemoryStore) UpsertProfile(_ context.Context, userID, language, preferences string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.profiles[userID]
	p.UserID = userID
	if strings.TrimSpace(language) != "" {
		p.Language = strings.TrimSpace(language)
	}
	if strings.TrimSpace(preferences) != "" {
		p.Preferences = strings.TrimSpace(preferences)
	}
	m.profiles[userID] = p
	return nil
}

func (m *MemoryStore) UpsertContact(_ context.Context, userID, label, phone, notes string) error {
	return fmt.Errorf("store: contacts not supported in memory store")
}
func (m *MemoryStore) ListContacts(_ context.Context, userID string) ([]Contact, error) {
	return nil, nil
}
func (m *MemoryStore) FindContact(_ context.Context, userID, labelOrPhone string) (Contact, error) {
	return Contact{}, fmt.Errorf("store: contact not found")
}
func (m *MemoryStore) LatestContact(_ context.Context, userID string) (Contact, error) {
	return Contact{}, fmt.Errorf("store: contact not found")
}
func (m *MemoryStore) CreateRelayPreview(_ context.Context, senderUserID, senderPhone, recipientPhone, label, body string) (RelaySlot, error) {
	return RelaySlot{}, fmt.Errorf("store: relay not supported in memory store")
}
func (m *MemoryStore) LatestPendingRelay(_ context.Context, senderUserID string) (RelaySlot, error) {
	return RelaySlot{}, fmt.Errorf("store: no pending relay")
}
func (m *MemoryStore) CancelPendingRelays(_ context.Context, senderUserID string) error {
	return nil
}
func (m *MemoryStore) ConfirmRelaySend(_ context.Context, senderUserID, previewToken string, ttl time.Duration) (RelaySlot, error) {
	return RelaySlot{}, fmt.Errorf("store: relay not supported in memory store")
}
func (m *MemoryStore) OpenRelayForRecipient(_ context.Context, recipientPhone string) (RelaySlot, error) {
	return RelaySlot{}, fmt.Errorf("store: no open relay")
}
func (m *MemoryStore) RecordRelayReply(_ context.Context, slotID, reply string) error {
	return nil
}
func (m *MemoryStore) TokenCredits(_ context.Context, userID string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.credits[userID].Balance, nil
}
func (m *MemoryStore) GrantTokenCredits(_ context.Context, userID string, delta int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.credits[userID]
	if delta > 0 {
		c.Balance += delta
		c.PackSize = int(delta)
		c.PackUsed = 0
	}
	m.credits[userID] = c
	return c.Balance, nil
}
func (m *MemoryStore) ConsumeTokenCredits(_ context.Context, userID string, n int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.credits[userID]
	c.Balance -= n
	if c.Balance < 0 {
		c.Balance = 0
	}
	c.PackUsed += int(n)
	m.credits[userID] = c
	return c.Balance, nil
}
func (m *MemoryStore) DebitMessage(_ context.Context, userID string, phone string, dailyBudget int) (DebitOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if dailyBudget < 0 || IsGroupPhone(phone) {
		return DebitOutcome{Allowed: true, Source: "unlimited"}, nil
	}
	u, ok := m.byID[userID]
	if !ok {
		return DebitOutcome{}, fmt.Errorf("store: user not found")
	}
	if u.FreeMessagesTotal <= 0 {
		u.FreeMessagesTotal = 20
	}
	if u.FreeMessagesUsed < u.FreeMessagesTotal {
		before := u.FreeMessagesUsed * 100 / u.FreeMessagesTotal
		u.FreeMessagesUsed++
		m.byID[userID] = u
		m.users[u.PhoneE164] = u
		after := u.FreeMessagesUsed * 100 / u.FreeMessagesTotal
		return DebitOutcome{
			Allowed: true, Source: "free", PercentUsed: after,
			Hit50: before < 50 && after >= 50, Hit80: before < 80 && after >= 80,
			FreeTotal: u.FreeMessagesTotal, FreeUsed: u.FreeMessagesUsed,
		}, nil
	}
	c := m.credits[userID]
	if c.Balance <= 0 {
		return DebitOutcome{Allowed: false, FreeTotal: u.FreeMessagesTotal, FreeUsed: u.FreeMessagesUsed}, nil
	}
	if c.PackSize <= 0 {
		c.PackSize = int(c.Balance)
		c.PackUsed = 0
	}
	before := 0
	if c.PackSize > 0 {
		before = c.PackUsed * 100 / c.PackSize
	}
	c.PackUsed++
	c.Balance--
	m.credits[userID] = c
	after := c.PackUsed * 100 / c.PackSize
	return DebitOutcome{
		Allowed: true, Source: "paid", PercentUsed: after,
		Hit50: before < 50 && after >= 50, Hit80: before < 80 && after >= 80,
		PackSize: c.PackSize, PackUsed: c.PackUsed,
		FreeTotal: u.FreeMessagesTotal, FreeUsed: u.FreeMessagesUsed, PaidBalance: c.Balance,
	}, nil
}
func (m *MemoryStore) GetRechargeSession(_ context.Context, userID string) (RechargeSession, error) {
	return RechargeSession{UserID: userID, State: "idle"}, nil
}
func (m *MemoryStore) SetRechargeSession(_ context.Context, userID, state string, amount int, chargePhone string) error {
	return nil
}
func (m *MemoryStore) ClearRechargeSession(_ context.Context, userID string) error { return nil }
func (m *MemoryStore) InsertMpesaPayment(_ context.Context, p MpesaPayment) error { return nil }
func (m *MemoryStore) MpesaReceipt(_ context.Context, checkout string) (string, int, error) {
	return "", 0, nil
}
func (m *MemoryStore) FinalizeMpesaPayment(_ context.Context, checkout string, resultCode int, resultDesc, receipt string, amount int) (string, int64, string, string, int64, error) {
	return "unknown", 0, "", "", 0, nil
}

func (m *MemoryStore) ScheduleReminder(_ context.Context, userID, phone, body string, fireAt time.Time, timezone, recurrence string) (Reminder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, err := NormalizeReminderRecurrence(recurrence)
	if err != nil {
		return Reminder{}, err
	}
	id := fmt.Sprintf("rem-%d", len(m.reminders)+1)
	r := Reminder{
		ID: id, UserID: userID, PhoneE164: phone, Body: body,
		FireAt: fireAt, Timezone: timezone, Recurrence: rec, Status: "pending", CreatedAt: time.Now(),
	}
	m.reminders = append(m.reminders, r)
	return r, nil
}
func (m *MemoryStore) ListPendingReminders(_ context.Context, userID string, limit int) ([]Reminder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Reminder
	for _, r := range m.reminders {
		if r.UserID == userID && r.Status == "pending" {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *MemoryStore) ListRecentFiredReminders(_ context.Context, userID string, limit int) ([]Reminder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Reminder
	for i := len(m.reminders) - 1; i >= 0; i-- {
		r := m.reminders[i]
		if r.UserID == userID && r.FiredAt != nil {
			out = append(out, r)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}
func (m *MemoryStore) CancelReminder(_ context.Context, userID, reminderID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.reminders {
		if r.UserID == userID && r.ID == reminderID && r.Status == "pending" {
			m.reminders[i].Status = "cancelled"
			return nil
		}
	}
	return fmt.Errorf("store: reminder not found")
}
func (m *MemoryStore) CancelReminderByBody(_ context.Context, userID, substr string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	sub := strings.ToLower(substr)
	for i, r := range m.reminders {
		if r.UserID == userID && r.Status == "pending" && strings.Contains(strings.ToLower(r.Body), sub) {
			m.reminders[i].Status = "cancelled"
			n++
		}
	}
	return n, nil
}
func (m *MemoryStore) ClaimDueReminders(_ context.Context, limit int) ([]Reminder, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var due []Reminder
	for i, r := range m.reminders {
		if r.Status != "pending" || r.FireAt.After(now) {
			continue
		}
		claimed := m.reminders[i]
		if next, ok := NextReminderFire(r.FireAt, r.Recurrence, r.Timezone); ok {
			for !next.After(now) {
				n2, ok2 := NextReminderFire(next, r.Recurrence, r.Timezone)
				if !ok2 {
					break
				}
				next = n2
			}
			m.reminders[i].FireAt = next
			t := now
			m.reminders[i].FiredAt = &t
			claimed.FireAt = next
			claimed.FiredAt = &t
		} else {
			m.reminders[i].Status = "fired"
			claimed.Status = "fired"
		}
		due = append(due, claimed)
		if limit > 0 && len(due) >= limit {
			break
		}
	}
	return due, nil
}

func (m *MemoryStore) LatestMessageStamp(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest time.Time
	for _, list := range m.msgs {
		for _, msg := range list {
			if msg.CreatedAt.After(latest) {
				latest = msg.CreatedAt
			}
		}
	}
	if latest.IsZero() {
		return "", nil
	}
	return latest.UTC().Format(time.RFC3339Nano), nil
}

func (m *MemoryStore) ListChats(_ context.Context, q string, limit int) ([]ChatSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 80
	}
	q = strings.ToLower(strings.TrimSpace(q))
	var out []ChatSummary
	for _, u := range m.byID {
		list := m.msgs[u.ID]
		if len(list) == 0 {
			continue
		}
		if q != "" {
			hay := strings.ToLower(u.PhoneE164 + " " + u.DisplayName)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		last := list[len(list)-1]
		out = append(out, ChatSummary{
			UserID: u.ID, PhoneE164: u.PhoneE164, DisplayName: u.DisplayName, Role: u.Role,
			IsGroup: IsGroupPhone(u.PhoneE164), LastDir: last.Direction, LastBody: last.Body,
			LastAt: last.CreatedAt, MsgCount: int64(len(list)),
		})
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryStore) MessagesByPhone(ctx context.Context, phone string, limit int, before *time.Time) (User, []Message, error) {
	phone = ResolveChatPhone(phone)
	u, err := m.GetUserByPhone(ctx, phone)
	if err != nil {
		return User{}, nil, err
	}
	msgs, err := m.RecentMessages(ctx, u.ID, limit)
	if err != nil {
		return u, nil, err
	}
	if before != nil && !before.IsZero() {
		var filtered []Message
		for _, msg := range msgs {
			if msg.CreatedAt.Before(*before) {
				filtered = append(filtered, msg)
			}
		}
		msgs = filtered
	}
	return u, msgs, nil
}
