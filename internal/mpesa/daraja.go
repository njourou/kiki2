package mpesa

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pricing: KSh 100 min → 50 messages (0.5 messages per shilling).
const (
	MinAmountKES      = 100
	MessagesPer100KES = 50
	DefaultAccount    = "Kiki2"
)

// MessagesForAmount returns paid message credits for a KES top-up.
func MessagesForAmount(kes int) int64 {
	if kes < MinAmountKES {
		return 0
	}
	per100 := MessagesPer100KES
	if v := strings.TrimSpace(os.Getenv("KIKI2_MESSAGES_PER_100_KES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			per100 = n
		}
	}
	return int64(kes) * int64(per100) / 100
}

// TokensForAmount aliases MessagesForAmount for payment rows that still store the credit count in a "tokens" column.
func TokensForAmount(kes int) int64 { return MessagesForAmount(kes) }

type Daraja struct {
	HTTP            *http.Client
	BaseURL         string
	ConsumerKey     string
	ConsumerSecret  string
	Shortcode       string
	Passkey         string
	PartyB          string
	TransactionType string
	CallbackURL     string
	AccountRef      string

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

func NewDarajaFromEnv() *Daraja {
	base := first("DARAJA_BASE_URL", "https://api.safaricom.co.ke")
	env := strings.ToLower(first("DARAJA_ENV", "production"))
	if env == "sandbox" && os.Getenv("DARAJA_BASE_URL") == "" {
		base = "https://sandbox.safaricom.co.ke"
	}
	return &Daraja{
		HTTP:            &http.Client{Timeout: 45 * time.Second},
		BaseURL:         strings.TrimRight(base, "/"),
		ConsumerKey:     os.Getenv("DARAJA_CONSUMER_KEY"),
		ConsumerSecret:  os.Getenv("DARAJA_CONSUMER_SECRET"),
		Shortcode:       first("DARAJA_SHORTCODE", "333908"),
		Passkey:         os.Getenv("DARAJA_PASSKEY"),
		PartyB:          first("DARAJA_PARTYB", first("DARAJA_SHORTCODE", "333908")),
		TransactionType: first("DARAJA_TRANSACTION_TYPE", "CustomerPayBillOnline"),
		CallbackURL:     first("KIKI2_DARAJA_CALLBACK_URL", os.Getenv("DARAJA_CALLBACK_URL")),
		AccountRef:      first("KIKI2_MPESA_ACCOUNT", DefaultAccount),
	}
}

func first(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func (d *Daraja) Enabled() bool {
	return d != nil && d.ConsumerKey != "" && d.ConsumerSecret != "" && d.Passkey != "" && d.CallbackURL != ""
}

func (d *Daraja) accessToken(ctx context.Context) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.token != "" && time.Now().Before(d.tokenExp.Add(-60*time.Second)) {
		return d.token, nil
	}
	u := d.BaseURL + "/oauth/v1/generate?" + url.Values{"grant_type": {"client_credentials"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(d.ConsumerKey+":"+d.ConsumerSecret)))
	res, err := d.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("daraja oauth HTTP %d", res.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   string `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	sec := 3599
	_, _ = fmt.Sscanf(out.ExpiresIn, "%d", &sec)
	d.token = out.AccessToken
	d.tokenExp = time.Now().Add(time.Duration(sec) * time.Second)
	return d.token, nil
}

type STKResult struct {
	CheckoutRequestID   string
	MerchantRequestID   string
	ResponseCode        string
	ResponseDescription string
	CustomerMessage     string
}

func (d *Daraja) STKPush(ctx context.Context, phone string, amount int) (STKResult, error) {
	phone = NormalizeKE(phone)
	if phone == "" {
		return STKResult{}, fmt.Errorf("invalid mpesa phone")
	}
	if amount < MinAmountKES {
		return STKResult{}, fmt.Errorf("minimum amount is KSh %d", MinAmountKES)
	}
	if !d.Enabled() {
		return STKResult{}, fmt.Errorf("daraja not configured")
	}
	token, err := d.accessToken(ctx)
	if err != nil {
		return STKResult{}, err
	}
	ts := time.Now().In(time.FixedZone("EAT", 3*3600)).Format("20060102150405")
	password := base64.StdEncoding.EncodeToString([]byte(d.Shortcode + d.Passkey + ts))
	payload := map[string]any{
		"BusinessShortCode": d.Shortcode,
		"Password":          password,
		"Timestamp":         ts,
		"TransactionType":   d.TransactionType,
		"Amount":            amount,
		"PartyA":            phone,
		"PartyB":            d.PartyB,
		"PhoneNumber":       phone,
		"CallBackURL":       d.CallbackURL,
		"AccountReference":  d.AccountRef,
		"TransactionDesc":   "Kiki2 messages",
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.BaseURL+"/mpesa/stkpush/v1/processrequest", bytes.NewReader(raw))
	if err != nil {
		return STKResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.HTTP.Do(req)
	if err != nil {
		return STKResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return STKResult{}, fmt.Errorf("stk HTTP %d: %s", res.StatusCode, truncate(string(body), 180))
	}
	var data map[string]any
	_ = json.Unmarshal(body, &data)
	return STKResult{
		CheckoutRequestID:   fmt.Sprint(data["CheckoutRequestID"]),
		MerchantRequestID:   fmt.Sprint(data["MerchantRequestID"]),
		ResponseCode:        fmt.Sprint(data["ResponseCode"]),
		ResponseDescription: fmt.Sprint(data["ResponseDescription"]),
		CustomerMessage:     fmt.Sprint(data["CustomerMessage"]),
	}, nil
}

func NormalizeKE(raw string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	if strings.HasPrefix(d, "0") && len(d) == 10 {
		d = "254" + d[1:]
	}
	if len(d) == 9 && (d[0] == '7' || d[0] == '1') {
		d = "254" + d
	}
	if strings.HasPrefix(d, "254") && len(d) == 12 {
		return d
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
