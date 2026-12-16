// Package phyll binds Phyll Collections' own Composio IG/FB accounts and shop admin API.
// Hard-scoped to phone +254725548525 / entities phyll-instagram and phyll-facebook.
package phyll

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	PhoneE164   = "+254725548525"
	CatalogAPI  = "https://phyll.marcktech.africa/api/products"
	ShopURL     = "https://www.phyllcollections.co.ke/"
	OrderWA     = "254725548525"
	ComposioAPI = "https://backend.composio.dev"
	IGUserID    = "28922970967353655"
	FBPageID    = "1979443465690154"
)

var entities = map[string]struct {
	UserID     string
	Toolkit    string
	AuthConfig string
}{
	"instagram": {UserID: "phyll-instagram", Toolkit: "instagram", AuthConfig: "ac_EMmp4oTbaBke"},
	"facebook":  {UserID: "phyll-facebook", Toolkit: "facebook", AuthConfig: "ac_TKn5FwVbKY8p"},
}

// Client talks to Composio + Phyll admin API. Safe for read tools; writes need Confirm + Live.
type Client struct {
	HTTP           *http.Client
	ComposioData   string // path to user_data.json
	AdminAPIURL    string
	AdminToken     string
	Live           bool // when false, write tools preview/queue only
	WorkspaceRoot  string
	WorkspaceID    string
}

func NewFromEnv() *Client {
	live := strings.EqualFold(os.Getenv("PHYLL_LIVE"), "1") ||
		strings.EqualFold(os.Getenv("PHYLL_LIVE"), "true")
	data := firstNonEmpty(
		os.Getenv("COMPOSIO_USER_DATA"),
		os.Getenv("KIKI2_COMPOSIO_USER_DATA"),
		"/srv/kiki2/secrets/composio_user_data.json",
		"/home/ubuntu/.composio/user_data.json",
	)
	return &Client{
		HTTP:          &http.Client{Timeout: 90 * time.Second},
		ComposioData:  data,
		AdminAPIURL:   strings.TrimRight(firstNonEmpty(os.Getenv("PHYLL_ADMIN_API_URL"), "https://phyll.marcktech.africa/api/admin"), "/"),
		AdminToken:    os.Getenv("PHYLL_ADMIN_TOKEN"),
		Live:          live,
		WorkspaceRoot: firstNonEmpty(os.Getenv("KIKI2_WORKSPACES_ROOT"), "/srv/kiki2/workspaces"),
		WorkspaceID:   "u_254725548525",
	}
}

func IsPhyllPhone(phone string) bool {
	p := strings.TrimSpace(phone)
	p = strings.ReplaceAll(p, " ", "")
	if !strings.HasPrefix(p, "+") && strings.HasPrefix(p, "254") {
		p = "+" + p
	}
	return p == PhoneE164
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type composioCfg struct {
	APIKey string `json:"api_key"`
	OrgID  string `json:"org_id"`
}

func (c *Client) loadComposio() (composioCfg, error) {
	raw, err := os.ReadFile(c.ComposioData)
	if err != nil {
		return composioCfg{}, fmt.Errorf("composio user_data: %w", err)
	}
	var cfg composioCfg
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return composioCfg{}, err
	}
	if cfg.APIKey == "" || cfg.OrgID == "" {
		return composioCfg{}, fmt.Errorf("composio user_data missing api_key/org_id")
	}
	return cfg, nil
}

func (c *Client) composioGet(ctx context.Context, path string, q url.Values) (map[string]any, error) {
	cfg, err := c.loadComposio()
	if err != nil {
		return nil, err
	}
	u := ComposioAPI + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-user-api-key", cfg.APIKey)
	req.Header.Set("x-org-id", cfg.OrgID)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("composio HTTP %d", res.StatusCode)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) composioPost(ctx context.Context, path string, payload any) (map[string]any, error) {
	cfg, err := c.loadComposio()
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ComposioAPI+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-user-api-key", cfg.APIKey)
	req.Header.Set("x-org-id", cfg.OrgID)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("composio HTTP %d", res.StatusCode)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ActiveAccount(ctx context.Context, kind string) (string, error) {
	b, ok := entities[kind]
	if !ok {
		return "", fmt.Errorf("unknown toolkit %q", kind)
	}
	q := url.Values{
		"user_ids":      {b.UserID},
		"toolkit_slugs": {b.Toolkit},
		"statuses":      {"ACTIVE"},
		"limit":         {"20"},
	}
	d, err := c.composioGet(ctx, "/api/v3/connected_accounts", q)
	if err != nil {
		return "", err
	}
	items, _ := d["items"].([]any)
	for _, raw := range items {
		it, _ := raw.(map[string]any)
		if it == nil || fmt.Sprint(it["status"]) != "ACTIVE" {
			continue
		}
		tk, _ := it["toolkit"].(map[string]any)
		if fmt.Sprint(tk["slug"]) != b.Toolkit {
			continue
		}
		uid := fmt.Sprint(it["user_id"])
		if uid != "" && uid != "<nil>" && uid != b.UserID {
			continue
		}
		id := fmt.Sprint(it["id"])
		if id != "" && id != "<nil>" {
			return id, nil
		}
	}
	return "", nil
}

func (c *Client) ConnectionStatus(ctx context.Context) (string, error) {
	ig, err := c.ActiveAccount(ctx, "instagram")
	if err != nil {
		return "", err
	}
	fb, err := c.ActiveAccount(ctx, "facebook")
	if err != nil {
		return "", err
	}
	out := map[string]any{
		"ok":                   true,
		"instagram_connected":  ig != "",
		"facebook_connected":   fb != "",
		"instagram_account_id": ig,
		"facebook_account_id":  fb,
		"instagram_user_id":    entities["instagram"].UserID,
		"facebook_user_id":     entities["facebook"].UserID,
		"ig_graph_user_id":     IGUserID,
		"facebook_page_id":     FBPageID,
		"shop":                 ShopURL,
		"catalog_api":          CatalogAPI,
		"admin_api_configured": c.AdminToken != "" && c.AdminAPIURL != "",
		"live_writes":          c.Live,
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

type Product struct {
	ID          any      `json:"id"`
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description string   `json:"description"`
	Price       any      `json:"price"`
	Category    string   `json:"category"`
	ImageURL    string   `json:"image_url"`
	IsActive    *bool    `json:"is_active"`
	GalleryURLs []string `json:"gallery_urls"`
}

func (c *Client) ListProducts(ctx context.Context, query, category string, limit int) (string, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 120 {
		limit = 120
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CatalogAPI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kiki2-phyll/1")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	var wrap struct {
		Data []Product `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return "", err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	cat := strings.ToLower(strings.TrimSpace(category))
	var matches []map[string]any
	for _, p := range wrap.Data {
		if p.IsActive != nil && !*p.IsActive {
			continue
		}
		bucket := guessCategory(p.Name + " " + p.Description)
		text := strings.ToLower(p.Name + " " + p.Description)
		if q != "" && !strings.Contains(text, q) {
			continue
		}
		if cat != "" && strings.ToLower(bucket) != cat {
			continue
		}
		priceLabel := "Price on request"
		var priceKES any
		switch v := p.Price.(type) {
		case float64:
			priceKES = int(v)
			priceLabel = fmt.Sprintf("KES %d", int(v))
		case json.Number:
			if n, err := v.Int64(); err == nil {
				priceKES = int(n)
				priceLabel = fmt.Sprintf("KES %d", n)
			}
		case string:
			if n, err := strconv.Atoi(strings.ReplaceAll(v, ",", "")); err == nil {
				priceKES = n
				priceLabel = fmt.Sprintf("KES %d", n)
			}
		}
		msg := fmt.Sprintf("Hi Phyll Collection, I'd like to order 1 x %s (%s). Please share availability and delivery details.", p.Name, priceLabel)
		matches = append(matches, map[string]any{
			"id": p.ID, "name": p.Name, "slug": p.Slug, "category": bucket,
			"price_kes": priceKES, "price_label": priceLabel, "description": p.Description,
			"image_url": p.ImageURL, "order_link": "https://wa.me/" + OrderWA + "?text=" + url.QueryEscape(msg),
		})
	}
	total := len(matches)
	if total > limit {
		matches = matches[:limit]
	}
	out := map[string]any{
		"ok": true, "shop": ShopURL, "total_matches": total,
		"free_delivery_note": "Free delivery on 3 pieces and above",
		"products":           matches,
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func guessCategory(s string) string {
	a := strings.ToLower(s)
	checks := []struct {
		re  *regexp.Regexp
		cat string
	}{
		{regexp.MustCompile(`(duvet|bedsheet|pillow|blanket|mosquito|sofa|curtain|fleece|towel|bedroom|mattress)`), "Home"},
		{regexp.MustCompile(`(sufuria|cookware|dish|knife|hotpot|pan|kettle|blender|chopper|sandwich|frier|spice|serving|cheffing|warmer)`), "Kitchen"},
		{regexp.MustCompile(`(dispenser|fan|washing|microwave|speaker|keyboard|pump|electric|burner|fridge|appliance)`), "Appliances"},
		{regexp.MustCompile(`(camp|bbq|barbeque|grill|sleeping bag|poncho|hiking|pool|swimming|outdoor|chair|tent)`), "Outdoor"},
	}
	for _, c := range checks {
		if c.re.MatchString(a) {
			return c.cat
		}
	}
	if strings.Contains(a, "kids") || strings.Contains(a, "school") || strings.Contains(a, "girls") {
		return "Kids"
	}
	return "Home"
}

func slugify(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevDash = false
		case r == ' ' || r == '-' || r == '_':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func (c *Client) resolveImage(src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", fmt.Errorf("empty image")
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return src, nil
	}
	// Map sandbox /workspace/... → host workspace path
	p := src
	p = strings.TrimPrefix(p, "MEDIA:")
	if strings.HasPrefix(p, "/workspace/") {
		p = filepath.Join(c.WorkspaceRoot, c.WorkspaceID, strings.TrimPrefix(p, "/workspace/"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.WorkspaceRoot, c.WorkspaceID, p)
	}
	p = filepath.Clean(p)
	root := filepath.Clean(filepath.Join(c.WorkspaceRoot, c.WorkspaceID)) + string(os.PathSeparator)
	if !strings.HasPrefix(p+string(os.PathSeparator), root) && p != strings.TrimSuffix(root, string(os.PathSeparator)) {
		return "", fmt.Errorf("image outside Phyll workspace")
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", fmt.Errorf("image not found: %s", src)
	}
	return p, nil
}

// ProductUpsert preview or live-add/update. confirm=false → summary only.
func (c *Client) ProductUpsert(ctx context.Context, mode, slugOrID, name, description string, price int, category string, images []string, confirm bool) (string, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if mode == "add" && name == "" {
		return "", fmt.Errorf("need product name")
	}
	if mode == "add" && description == "" {
		return "", fmt.Errorf("need short description")
	}
	if mode == "add" && (price <= 0 || price > 2_000_000) {
		return "", fmt.Errorf("price must be a whole KES amount")
	}
	resolved := make([]string, 0, len(images))
	for _, img := range images {
		p, err := c.resolveImage(img)
		if err != nil {
			return "", err
		}
		resolved = append(resolved, p)
	}
	if mode == "add" && len(resolved) == 0 {
		return "", fmt.Errorf("need at least one product photo")
	}
	slug := slugify(name)
	if mode == "update" && slugOrID != "" {
		slug = slugOrID
	}
	preview := map[string]any{
		"ok": true, "mode": mode, "confirm_required": !confirm,
		"name": name, "slug": slugify(name), "description": description,
		"price_kes": price, "category": category, "images": resolved,
		"shop": ShopURL, "live_writes_enabled": c.Live,
		"admin_configured": c.AdminToken != "" && c.AdminAPIURL != "",
	}
	if !confirm {
		preview["status"] = "preview"
		preview["hint"] = "Read this back to Phyll. After she says yes, call again with confirm=true."
		b, _ := json.Marshal(preview)
		return string(b), nil
	}
	if !c.Live {
		preview["status"] = "queued_local"
		preview["hint"] = "PHYLL_LIVE is off — not writing to the shop. Enable PHYLL_LIVE=1 on the worker after Phyll confirms you may publish."
		b, _ := json.Marshal(preview)
		return string(b), nil
	}
	if c.AdminToken == "" || c.AdminAPIURL == "" {
		return "", fmt.Errorf("PHYLL_ADMIN_TOKEN / PHYLL_ADMIN_API_URL not configured")
	}
	fields := map[string]string{}
	if name != "" {
		fields["name"] = name
	}
	if description != "" {
		fields["description"] = description
	}
	if price > 0 {
		fields["price"] = strconv.Itoa(price)
	}
	if category != "" {
		fields["category"] = category
	}
	path := "/products"
	method := "POST"
	if mode == "update" {
		path = "/products/" + url.PathEscape(slug)
		method = "PATCH"
	}
	resp, err := c.adminMultipart(ctx, method, path, fields, resolved)
	if err != nil {
		return "", err
	}
	out := map[string]any{"ok": true, "status": "live", "mode": mode, "response": resp, "shop": ShopURL}
	b, _ := json.Marshal(out)
	return string(b), nil
}

func (c *Client) adminMultipart(ctx context.Context, method, path string, fields map[string]string, images []string) (map[string]any, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if method == "PATCH" {
		_ = w.WriteField("_method", "PATCH")
	}
	for _, img := range images {
		if strings.HasPrefix(img, "http://") || strings.HasPrefix(img, "https://") {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, img, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "kiki2-phyll/1")
			res, err := c.HTTP.Do(req)
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(res.Body, 15<<20))
			res.Body.Close()
			if err != nil {
				return nil, err
			}
			part, err := w.CreateFormFile("images[]", filepath.Base(img)+".jpg")
			if err != nil {
				return nil, err
			}
			if _, err := part.Write(data); err != nil {
				return nil, err
			}
			continue
		}
		f, err := os.Open(img)
		if err != nil {
			return nil, err
		}
		part, err := w.CreateFormFile("images[]", filepath.Base(img))
		if err != nil {
			f.Close()
			return nil, err
		}
		_, err = io.Copy(part, io.LimitReader(f, 15<<20))
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.AdminAPIURL+path, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.AdminToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("admin HTTP %d: %s", res.StatusCode, truncate(string(body), 200))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return map[string]any{"raw": string(body)}, nil
	}
	return out, nil
}

// RunSocial executes a Composio IG/FB tool. Write slugs require confirm + Live.
func (c *Client) RunSocial(ctx context.Context, toolkit, slug string, argsJSON string, confirm bool) (string, error) {
	toolkit = strings.ToLower(strings.TrimSpace(toolkit))
	slug = strings.TrimSpace(slug)
	b, ok := entities[toolkit]
	if !ok {
		return "", fmt.Errorf("toolkit must be instagram or facebook")
	}
	if slug == "" {
		return "", fmt.Errorf("tool_slug required")
	}
	write := isWriteSlug(slug)
	if write && !confirm {
		out := map[string]any{
			"ok": true, "status": "preview", "toolkit": toolkit, "tool_slug": slug,
			"hint": "This would publish/change something public. Read it back; after Phyll says yes, call again with confirm=true.",
			"live_writes_enabled": c.Live,
		}
		raw, _ := json.Marshal(out)
		return string(raw), nil
	}
	if write && !c.Live {
		out := map[string]any{
			"ok": true, "status": "blocked", "toolkit": toolkit, "tool_slug": slug,
			"hint": "PHYLL_LIVE is off on kiki2 — not publishing. Flip PHYLL_LIVE=1 when ready for live posts.",
		}
		raw, _ := json.Marshal(out)
		return string(raw), nil
	}
	ca, err := c.ActiveAccount(ctx, toolkit)
	if err != nil {
		return "", err
	}
	if ca == "" {
		return "", fmt.Errorf("%s not connected (ACTIVE)", toolkit)
	}
	var args map[string]any
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("bad arguments_json: %w", err)
		}
	}
	if args == nil {
		args = map[string]any{}
	}
	d, err := c.composioPost(ctx, "/api/v3.1/tools/execute/"+url.PathEscape(slug), map[string]any{
		"connected_account_id": ca,
		"user_id":              b.UserID,
		"arguments":            args,
	})
	if err != nil {
		return "", err
	}
	out := map[string]any{"ok": true, "status": "executed", "toolkit": toolkit, "tool_slug": slug, "result": d}
	raw, _ := json.Marshal(out)
	return string(raw), nil
}

func isWriteSlug(slug string) bool {
	u := strings.ToUpper(slug)
	for _, w := range []string{"CREATE", "PUBLISH", "SEND", "REPLY", "DELETE", "UPDATE", "UPLOAD", "ADD_", "ASSIGN", "REMOVE", "LIKE", "UNLIKE"} {
		if strings.Contains(u, w) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
