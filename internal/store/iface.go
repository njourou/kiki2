package store

import (
	"context"
	"time"
)

// UsersAndMemory is the persistence surface the gateway/worker need.
type UsersAndMemory interface {
	UpsertUserByPhone(ctx context.Context, phone, displayName, role string) (User, error)
	GetUserByPhone(ctx context.Context, phone string) (User, error)
	AppendMessage(ctx context.Context, userID, direction, providerMsgID, body string) error
	RecentMessages(ctx context.Context, userID string, limit int) ([]Message, error)
	OpenWorkingNotes(ctx context.Context, userID string) ([]WorkingNote, error)
	UpsertWorkingNote(ctx context.Context, userID, kind, content string) error
	CompleteWorkingNote(ctx context.Context, userID, noteID string) error
	CompleteWorkingNoteByContent(ctx context.Context, userID, contentSubstr string) error
	AddMemory(ctx context.Context, userID, kind, content string, embedding []float32) error
	SearchMemories(ctx context.Context, userID, query string, embedding []float32, limit int) ([]Memory, error)
	UsageToday(ctx context.Context, userID string) (UsageDay, error)
	AddUsage(ctx context.Context, userID string, prompt, completion, loops, inN, outN int) error
	UpsertLegacyRoster(ctx context.Context, phone, name, username, source string) error
	LegacyFreshStart(ctx context.Context, phone string) (name string, needsAck bool, err error)
	MarkFreshStartAck(ctx context.Context, phone string) error
	UpsertLegacyGroup(ctx context.Context, jid, slug, displayName, prompt, memory, source string) error
	UpsertGroupUser(ctx context.Context, jid, slug, displayName string) (User, error)
	GetLegacyGroupByPhone(ctx context.Context, phone string) (LegacyGroup, error)
	MarkGroupFreshStartAck(ctx context.Context, phone string) error
	GetProfile(ctx context.Context, userID string) (UserProfile, error)
	UpsertProfile(ctx context.Context, userID, language, preferences string) error
	UpsertContact(ctx context.Context, userID, label, phone, notes string) error
	ListContacts(ctx context.Context, userID string) ([]Contact, error)
	FindContact(ctx context.Context, userID, labelOrPhone string) (Contact, error)
	LatestContact(ctx context.Context, userID string) (Contact, error)
	CreateRelayPreview(ctx context.Context, senderUserID, senderPhone, recipientPhone, label, body string) (RelaySlot, error)
	LatestPendingRelay(ctx context.Context, senderUserID string) (RelaySlot, error)
	CancelPendingRelays(ctx context.Context, senderUserID string) error
	ConfirmRelaySend(ctx context.Context, senderUserID, previewToken string, ttl time.Duration) (RelaySlot, error)
	OpenRelayForRecipient(ctx context.Context, recipientPhone string) (RelaySlot, error)
	RecordRelayReply(ctx context.Context, slotID, reply string) error
	TokenCredits(ctx context.Context, userID string) (int64, error)
	GrantTokenCredits(ctx context.Context, userID string, delta int64) (int64, error)
	ConsumeTokenCredits(ctx context.Context, userID string, n int64) (int64, error)
	DebitMessage(ctx context.Context, userID string, phone string, dailyBudget int) (DebitOutcome, error)
	GetRechargeSession(ctx context.Context, userID string) (RechargeSession, error)
	SetRechargeSession(ctx context.Context, userID, state string, amount int, chargePhone string) error
	ClearRechargeSession(ctx context.Context, userID string) error
	InsertMpesaPayment(ctx context.Context, p MpesaPayment) error
	MpesaReceipt(ctx context.Context, checkout string) (receipt string, amountKES int, err error)
	FinalizeMpesaPayment(ctx context.Context, checkout string, resultCode int, resultDesc, receipt string, amount int) (status string, tokens int64, userID, chatPhone string, bal int64, err error)
	SetDailyBudget(ctx context.Context, userID string, budget int) error
	ScheduleReminder(ctx context.Context, userID, phone, body string, fireAt time.Time, timezone, recurrence string) (Reminder, error)
	ListPendingReminders(ctx context.Context, userID string, limit int) ([]Reminder, error)
	ListRecentFiredReminders(ctx context.Context, userID string, limit int) ([]Reminder, error)
	CancelReminder(ctx context.Context, userID, reminderID string) error
	CancelReminderByBody(ctx context.Context, userID, substr string) (int64, error)
	ClaimDueReminders(ctx context.Context, limit int) ([]Reminder, error)
	ListChats(ctx context.Context, q string, limit int) ([]ChatSummary, error)
	MessagesByPhone(ctx context.Context, phone string, limit int, before *time.Time) (User, []Message, error)
	LatestMessageStamp(ctx context.Context) (string, error)
}

// ByID is optional lookup used by workers.
type ByID interface {
	GetUserByID(ctx context.Context, id string) (User, error)
}
