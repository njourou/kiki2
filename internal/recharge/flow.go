package recharge

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/njourou/kiki2/internal/mpesa"
	"github.com/njourou/kiki2/internal/outbox"
	"github.com/njourou/kiki2/internal/store"
)

const OverLimitText = `You've used up your allowance 🙂

Reply *1* to recharge via M-Pesa.`

const (
	askAmount = `How much would you like to top up? Minimum *KSh 100*. Reply with the amount, e.g. *200*.`
	askPhone  = `Pay with this WhatsApp number (*%s*)?
Reply *1* for same number, or send a different M-Pesa number.`
	stkSent   = `Sawa! Check *%s* for the KSh %d M-Pesa prompt and enter your PIN 🙂`
	stkFail   = `Hmm, the M-Pesa prompt didn't go through. No stress — reply *1* and we'll try again.`
	minAmt    = `Top ups start from *KSh %d*. Reply with an amount, e.g. *%d*.`
	cancelled = `Okay, cancelled. Reply *1* anytime you want to recharge.`
)

var amountOnly = regexp.MustCompile(`(?i)^\s*(?:ksh\.?\s*|kes\s*)?(\d{1,6})\s*$`)
var phoneOnly = regexp.MustCompile(`(?i)^\s*(?:\+?254|0)?[17]\d{8}\s*$`)

type Bus interface {
	Enqueue(ctx context.Context, msg outbox.Message) error
}

type Flow struct {
	Store  store.UsersAndMemory
	Daraja *mpesa.Daraja
	Outbox Bus
}

// Handle returns (handled, error). When handled=true the inbound must not be queued to Hermes.
func (f *Flow) Handle(ctx context.Context, user store.User, body string) (bool, error) {
	if store.IsGroupPhone(user.PhoneE164) {
		return false, nil
	}
	text := strings.TrimSpace(body)
	rs, err := f.Store.GetRechargeSession(ctx, user.ID)
	if err != nil {
		return false, err
	}

	low := strings.ToLower(text)
	if low == "cancel" || low == "stop" {
		if rs.State != "idle" {
			_ = f.Store.ClearRechargeSession(ctx, user.ID)
			_ = f.reply(ctx, user, cancelled)
			return true, nil
		}
	}

	switch rs.State {
	case "await_amount":
		return true, f.onAmount(ctx, user, text)
	case "await_phone":
		return true, f.onPhone(ctx, user, rs, text)
	case "await_stk":
		if isStart(text) {
			return true, f.StartFromBody(ctx, user, text)
		}
		return false, nil
	default:
		if isStart(text) {
			return true, f.StartFromBody(ctx, user, text)
		}
		return false, nil
	}
}

func isStart(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "1" || t == "recharge" || t == "topup" || t == "top up" {
		return true
	}
	return strings.HasPrefix(t, "recharge") || strings.HasPrefix(t, "topup") || strings.HasPrefix(t, "top up")
}

// StartFromBody handles "1" / "recharge 200" entry including amount shortcut.
func (f *Flow) StartFromBody(ctx context.Context, user store.User, body string) error {
	t := strings.TrimSpace(body)
	low := strings.ToLower(t)
	rest := t
	for _, p := range []string{"recharge", "top up", "topup"} {
		if strings.HasPrefix(low, p) {
			rest = strings.TrimSpace(t[len(p):])
			break
		}
	}
	if low == "1" || strings.HasPrefix(low, "1 ") {
		rest = strings.TrimSpace(strings.TrimPrefix(low, "1"))
	}
	if amt, ok := parseAmount(rest); ok {
		return f.acceptAmount(ctx, user, amt)
	}
	_ = f.Store.SetRechargeSession(ctx, user.ID, "await_amount", 0, "")
	return f.reply(ctx, user, askAmount)
}

func (f *Flow) onAmount(ctx context.Context, user store.User, text string) error {
	if isStart(text) && !amountOnly.MatchString(text) {
		return f.reply(ctx, user, askAmount)
	}
	amt, ok := parseAmount(text)
	if !ok {
		return f.reply(ctx, user, fmt.Sprintf(minAmt, mpesa.MinAmountKES, mpesa.MinAmountKES))
	}
	if amt < mpesa.MinAmountKES {
		return f.reply(ctx, user, fmt.Sprintf(minAmt, mpesa.MinAmountKES, mpesa.MinAmountKES))
	}
	return f.acceptAmount(ctx, user, amt)
}

func (f *Flow) acceptAmount(ctx context.Context, user store.User, amt int) error {
	_ = f.Store.SetRechargeSession(ctx, user.ID, "await_phone", amt, "")
	disp := user.PhoneE164
	if !strings.HasPrefix(disp, "+") {
		disp = "+" + disp
	}
	return f.reply(ctx, user, fmt.Sprintf(askPhone, disp))
}

func (f *Flow) onPhone(ctx context.Context, user store.User, rs store.RechargeSession, text string) error {
	t := strings.TrimSpace(text)
	low := strings.ToLower(t)
	charge := ""
	switch {
	case low == "1" || low == "same" || low == "yes" || low == "sawa" || low == "ndio" || low == "ndiyo":
		charge = mpesa.NormalizeKE(user.PhoneE164)
	case phoneOnly.MatchString(t) || mpesa.NormalizeKE(t) != "":
		charge = mpesa.NormalizeKE(t)
	default:
		return f.reply(ctx, user, fmt.Sprintf(askPhone, user.PhoneE164))
	}
	if charge == "" {
		return f.reply(ctx, user, "That number doesn't look right. Send a Kenyan M-Pesa number, or *1* for this WhatsApp line.")
	}
	return f.sendSTK(ctx, user, rs.AmountKES, charge)
}

func (f *Flow) sendSTK(ctx context.Context, user store.User, amount int, chargePhone string) error {
	msgs := mpesa.MessagesForAmount(amount)
	_ = f.Store.SetRechargeSession(ctx, user.ID, "await_stk", amount, chargePhone)
	_ = f.reply(ctx, user, fmt.Sprintf("Got it — charging *%s* KSh %d. Sending the prompt…", formatPhone(chargePhone), amount))

	if f.Daraja == nil || !f.Daraja.Enabled() {
		_ = f.Store.ClearRechargeSession(ctx, user.ID)
		return f.reply(ctx, user, stkFail)
	}
	res, err := f.Daraja.STKPush(ctx, chargePhone, amount)
	if err != nil || res.CheckoutRequestID == "" || res.CheckoutRequestID == "<nil>" {
		_ = f.Store.ClearRechargeSession(ctx, user.ID)
		return f.reply(ctx, user, stkFail)
	}
	_ = f.Store.InsertMpesaPayment(ctx, store.MpesaPayment{
		CheckoutRequestID: res.CheckoutRequestID,
		MerchantRequestID: res.MerchantRequestID,
		UserID:            user.ID,
		ChatPhone:         store.NormalizePhoneE164(user.PhoneE164),
		ChargePhone:       chargePhone,
		AmountKES:         amount,
		Tokens:            msgs,
	})
	return f.reply(ctx, user, fmt.Sprintf(stkSent, formatPhone(chargePhone), amount))
}

func (f *Flow) reply(ctx context.Context, user store.User, body string) error {
	_ = f.Store.AppendMessage(ctx, user.ID, "out", "", body)
	if f.Outbox == nil {
		return nil
	}
	return f.Outbox.Enqueue(ctx, outbox.Message{UserID: user.ID, Phone: user.PhoneE164, Body: body})
}

func parseAmount(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	m := amountOnly.FindStringSubmatch(text)
	if m == nil {
		// allow "recharge 200" leftovers
		re := regexp.MustCompile(`(?i)(?:ksh\.?\s*|kes\s*)?(\d{2,6})`)
		m2 := re.FindStringSubmatch(text)
		if m2 == nil {
			return 0, false
		}
		n, err := strconv.Atoi(m2[1])
		return n, err == nil
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

func formatPhone(p string) string {
	if strings.HasPrefix(p, "254") {
		return "+" + p
	}
	return p
}
