package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type RechargeSession struct {
	UserID      string
	State       string
	AmountKES   int
	ChargePhone string
	UpdatedAt   time.Time
}

type MpesaPayment struct {
	CheckoutRequestID string
	MerchantRequestID string
	UserID            string
	ChatPhone         string
	ChargePhone       string
	AmountKES         int
	Tokens            int64 // message credits stamped at STK time
	Status            string
	ResultCode        *int
	ResultDesc        string
	MpesaReceipt      string
}

// DebitOutcome is the result of charging one inbound WhatsApp turn.
type DebitOutcome struct {
	Allowed     bool
	Source      string // "unlimited", "free", "paid"
	PercentUsed int    // 0–100 of the pool just drawn from (after debit)
	Hit50       bool
	Hit80       bool
	PackSize    int
	PackUsed    int
	FreeTotal   int
	FreeUsed    int
	PaidBalance int64
}

func (s *Store) TokenCredits(ctx context.Context, userID string) (int64, error) {
	var bal int64
	err := s.Pool.QueryRow(ctx, `SELECT balance FROM token_credits WHERE user_id=$1::uuid`, userID).Scan(&bal)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return bal, err
}

func (s *Store) GrantTokenCredits(ctx context.Context, userID string, delta int64) (int64, error) {
	if delta == 0 {
		return s.TokenCredits(ctx, userID)
	}
	var bal int64
	err := s.Pool.QueryRow(ctx, `
INSERT INTO token_credits (user_id, balance, pack_size, pack_used, updated_at)
VALUES ($1::uuid, GREATEST($2,0), GREATEST($2,0)::int, 0, NOW())
ON CONFLICT (user_id) DO UPDATE SET
  balance = GREATEST(token_credits.balance + EXCLUDED.balance, 0),
  pack_size = CASE WHEN $2 > 0 THEN GREATEST($2,0)::int ELSE token_credits.pack_size END,
  pack_used = CASE WHEN $2 > 0 THEN 0 ELSE token_credits.pack_used END,
  updated_at = NOW()
RETURNING balance`, userID, delta).Scan(&bal)
	return bal, err
}

func (s *Store) ConsumeTokenCredits(ctx context.Context, userID string, n int64) (int64, error) {
	if n <= 0 {
		return s.TokenCredits(ctx, userID)
	}
	var bal int64
	err := s.Pool.QueryRow(ctx, `
INSERT INTO token_credits (user_id, balance, updated_at)
VALUES ($1::uuid, 0, NOW())
ON CONFLICT (user_id) DO UPDATE SET
  balance = GREATEST(token_credits.balance - $2, 0),
  pack_used = LEAST(token_credits.pack_used + $2::int, GREATEST(token_credits.pack_size, token_credits.pack_used + $2::int)),
  updated_at = NOW()
RETURNING balance`, userID, n).Scan(&bal)
	return bal, err
}

// DebitMessage consumes one message credit (free allotment first, then paid).
// Unlimited users (DailyBudget < 0 or group phones) always succeed without debit.
func (s *Store) DebitMessage(ctx context.Context, userID string, phone string, dailyBudget int) (DebitOutcome, error) {
	if dailyBudget < 0 || IsGroupPhone(phone) {
		return DebitOutcome{Allowed: true, Source: "unlimited"}, nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return DebitOutcome{}, err
	}
	defer tx.Rollback(ctx)

	var freeTotal, freeUsed int
	err = tx.QueryRow(ctx, `
SELECT COALESCE(free_messages_total,20), COALESCE(free_messages_used,0)
FROM users WHERE id=$1::uuid FOR UPDATE`, userID).Scan(&freeTotal, &freeUsed)
	if err != nil {
		return DebitOutcome{}, err
	}
	if freeTotal <= 0 {
		freeTotal = 20
	}

	if freeUsed < freeTotal {
		before := pct(freeUsed, freeTotal)
		freeUsed++
		_, err = tx.Exec(ctx, `
UPDATE users SET free_messages_used=$2, updated_at=NOW() WHERE id=$1::uuid`, userID, freeUsed)
		if err != nil {
			return DebitOutcome{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return DebitOutcome{}, err
		}
		after := pct(freeUsed, freeTotal)
		return DebitOutcome{
			Allowed: true, Source: "free",
			PercentUsed: after, Hit50: before < 50 && after >= 50, Hit80: before < 80 && after >= 80,
			FreeTotal: freeTotal, FreeUsed: freeUsed,
		}, nil
	}

	var bal int64
	var packSize, packUsed int
	err = tx.QueryRow(ctx, `
INSERT INTO token_credits (user_id, balance, pack_size, pack_used, updated_at)
VALUES ($1::uuid, 0, 0, 0, NOW())
ON CONFLICT (user_id) DO UPDATE SET updated_at = token_credits.updated_at
RETURNING balance, COALESCE(pack_size,0), COALESCE(pack_used,0)`, userID).Scan(&bal, &packSize, &packUsed)
	if err != nil {
		return DebitOutcome{}, err
	}
	if bal <= 0 {
		_ = tx.Commit(ctx)
		return DebitOutcome{Allowed: false, FreeTotal: freeTotal, FreeUsed: freeUsed, PaidBalance: 0}, nil
	}

	if packSize <= 0 {
		packSize = int(bal)
		packUsed = 0
	}
	before := pct(packUsed, packSize)
	packUsed++
	bal--
	err = tx.QueryRow(ctx, `
UPDATE token_credits SET balance=$2, pack_size=$3, pack_used=$4, updated_at=NOW()
WHERE user_id=$1::uuid
RETURNING balance`, userID, bal, packSize, packUsed).Scan(&bal)
	if err != nil {
		return DebitOutcome{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DebitOutcome{}, err
	}
	after := pct(packUsed, packSize)
	return DebitOutcome{
		Allowed: true, Source: "paid",
		PercentUsed: after, Hit50: before < 50 && after >= 50, Hit80: before < 80 && after >= 80,
		PackSize: packSize, PackUsed: packUsed,
		FreeTotal: freeTotal, FreeUsed: freeUsed, PaidBalance: bal,
	}, nil
}

func pct(used, total int) int {
	if total <= 0 {
		return 100
	}
	p := used * 100 / total
	if p > 100 {
		return 100
	}
	if p < 0 {
		return 0
	}
	return p
}

func (s *Store) GetRechargeSession(ctx context.Context, userID string) (RechargeSession, error) {
	var rs RechargeSession
	err := s.Pool.QueryRow(ctx, `
SELECT user_id::text, state, amount_kes, charge_phone, updated_at
FROM recharge_sessions WHERE user_id=$1::uuid`, userID).Scan(
		&rs.UserID, &rs.State, &rs.AmountKES, &rs.ChargePhone, &rs.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return RechargeSession{UserID: userID, State: "idle"}, nil
	}
	return rs, err
}

func (s *Store) SetRechargeSession(ctx context.Context, userID, state string, amount int, chargePhone string) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO recharge_sessions (user_id, state, amount_kes, charge_phone, updated_at)
VALUES ($1::uuid, $2, $3, $4, NOW())
ON CONFLICT (user_id) DO UPDATE SET
  state = EXCLUDED.state,
  amount_kes = EXCLUDED.amount_kes,
  charge_phone = EXCLUDED.charge_phone,
  updated_at = NOW()`, userID, state, amount, strings.TrimSpace(chargePhone))
	return err
}

func (s *Store) ClearRechargeSession(ctx context.Context, userID string) error {
	return s.SetRechargeSession(ctx, userID, "idle", 0, "")
}

func (s *Store) InsertMpesaPayment(ctx context.Context, p MpesaPayment) error {
	if p.CheckoutRequestID == "" {
		return fmt.Errorf("store: checkout id required")
	}
	_, err := s.Pool.Exec(ctx, `
INSERT INTO mpesa_payments (
  checkout_request_id, merchant_request_id, user_id, chat_phone, charge_phone,
  amount_kes, tokens, status
) VALUES ($1,$2,$3::uuid,$4,$5,$6,$7,'pending')
ON CONFLICT (checkout_request_id) DO NOTHING`,
		p.CheckoutRequestID, p.MerchantRequestID, p.UserID, p.ChatPhone, p.ChargePhone, p.AmountKES, p.Tokens)
	return err
}

// MpesaReceipt looks up the stored Safaricom receipt for a checkout (post-finalize fallback).
func (s *Store) MpesaReceipt(ctx context.Context, checkout string) (receipt string, amountKES int, err error) {
	err = s.Pool.QueryRow(ctx, `
SELECT COALESCE(mpesa_receipt,''), amount_kes
FROM mpesa_payments WHERE checkout_request_id=$1`, checkout).Scan(&receipt, &amountKES)
	return receipt, amountKES, err
}

func (s *Store) FinalizeMpesaPayment(ctx context.Context, checkout string, resultCode int, resultDesc, receipt string, amount int) (status string, tokens int64, userID, chatPhone string, bal int64, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", 0, "", "", 0, err
	}
	defer tx.Rollback(ctx)

	var p MpesaPayment
	err = tx.QueryRow(ctx, `
SELECT checkout_request_id, user_id::text, chat_phone, charge_phone, amount_kes, tokens, status
FROM mpesa_payments WHERE checkout_request_id=$1 FOR UPDATE`, checkout).Scan(
		&p.CheckoutRequestID, &p.UserID, &p.ChatPhone, &p.ChargePhone, &p.AmountKES, &p.Tokens, &p.Status,
	)
	if err == pgx.ErrNoRows {
		return "unknown", 0, "", "", 0, nil
	}
	if err != nil {
		return "", 0, "", "", 0, err
	}
	if p.Status == "success" {
		b, _ := s.TokenCredits(ctx, p.UserID)
		return "already", p.Tokens, p.UserID, p.ChatPhone, b, nil
	}
	if resultCode != 0 {
		_, err = tx.Exec(ctx, `
UPDATE mpesa_payments SET status='failed', result_code=$2, result_desc=$3, updated_at=NOW()
WHERE checkout_request_id=$1`, checkout, resultCode, resultDesc)
		if err != nil {
			return "", 0, "", "", 0, err
		}
		_ = tx.Commit(ctx)
		return "failed", p.Tokens, p.UserID, p.ChatPhone, 0, nil
	}
	if amount <= 0 {
		amount = p.AmountKES
	}
	// Prefer credits stamped at STK time; if paid amount differs, scale.
	creditMsgs := p.Tokens
	if amount != p.AmountKES && p.AmountKES > 0 && creditMsgs > 0 {
		creditMsgs = creditMsgs * int64(amount) / int64(p.AmountKES)
	}
	_, err = tx.Exec(ctx, `
UPDATE mpesa_payments SET status='success', result_code=0, result_desc=$2, mpesa_receipt=$3,
  amount_kes=$4, tokens=$5, updated_at=NOW()
WHERE checkout_request_id=$1`, checkout, resultDesc, receipt, amount, creditMsgs)
	if err != nil {
		return "", 0, "", "", 0, err
	}
	err = tx.QueryRow(ctx, `
INSERT INTO token_credits (user_id, balance, pack_size, pack_used, updated_at)
VALUES ($1::uuid, $2, $2::int, 0, NOW())
ON CONFLICT (user_id) DO UPDATE SET
  balance = token_credits.balance + EXCLUDED.balance,
  pack_size = EXCLUDED.pack_size,
  pack_used = 0,
  updated_at = NOW()
RETURNING balance`, p.UserID, creditMsgs).Scan(&bal)
	if err != nil {
		return "", 0, "", "", 0, err
	}
	_, _ = tx.Exec(ctx, `
UPDATE recharge_sessions SET state='idle', amount_kes=0, charge_phone='', updated_at=NOW()
WHERE user_id=$1::uuid`, p.UserID)
	if err := tx.Commit(ctx); err != nil {
		return "", 0, "", "", 0, err
	}
	return "credited", creditMsgs, p.UserID, p.ChatPhone, bal, nil
}
