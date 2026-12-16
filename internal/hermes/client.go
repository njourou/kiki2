package hermes

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Client talks to Hermes OpenAI-compatible HTTP API (kiki2 listens on :19642).
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	Model      string
	// SessionID scopes Hermes history to one user (X-Hermes-Session-Id).
	SessionID string
	// MaxTokens caps completion size (WhatsApp-friendly default when >0).
	MaxTokens int
	// TokenBudget is the remaining daily allowance for this turn. When live
	// usage reaches it, InterruptActive is called so Hermes stops mid-reply.
	TokenBudget int

	mu        sync.Mutex
	activeRun string
}

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type ToolDef struct {
	Type     string             `json:"type"` // "function"
	Function ToolFunctionSchema `json:"function"`
}

type ToolFunctionSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type ToolCall struct {
	ID   string `json:"id"`
	Type string `json:"type,omitempty"`
	Name string `json:"-"`
	Args string `json:"-"`
	// OpenAI nested shape
	Function *struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function,omitempty"`
}

func (t *ToolCall) UnmarshalJSON(data []byte) error {
	type raw struct {
		ID       string `json:"id"`
		Type     string `json:"type,omitempty"`
		Name     string `json:"name,omitempty"`
		Args     string `json:"arguments,omitempty"`
		Function *struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function,omitempty"`
	}
	var r raw
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	t.ID = r.ID
	t.Type = r.Type
	t.Function = r.Function
	t.Name = r.Name
	t.Args = r.Args
	if t.Function != nil {
		if t.Name == "" {
			t.Name = t.Function.Name
		}
		if t.Args == "" {
			t.Args = t.Function.Arguments
		}
	}
	return nil
}

func (t ToolCall) MarshalJSON() ([]byte, error) {
	type out struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	o := out{ID: t.ID, Type: "function"}
	if o.ID == "" {
		o.ID = "call_0"
	}
	name, args := t.Name, t.Args
	if t.Function != nil {
		if name == "" {
			name = t.Function.Name
		}
		if args == "" {
			args = t.Function.Arguments
		}
	}
	o.Function.Name = name
	o.Function.Arguments = args
	return json.Marshal(o)
}

type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Tools       []ToolDef `json:"tools,omitempty"`
	ToolChoice  any       `json:"tool_choice,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
}

type ChatResponse struct {
	ID      string `json:"id"`
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
		Delta        *struct {
			Role      string     `json:"role"`
			Content   string     `json:"content"`
			ToolCalls []ToolCall `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type TurnResult struct {
	Reply            string
	PromptTokens     int
	CompletionTokens int
	ToolCalls        []ToolCall
	RawAssistant     Message // for appending to history when tools were used
	RunID            string
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		HTTPClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		Model:     "default",
		MaxTokens: 2048,
	}
}

func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return err
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("hermes health: %s %s", res.Status, b)
	}
	return nil
}

func (c *Client) setActiveRun(id string) {
	c.mu.Lock()
	c.activeRun = id
	c.mu.Unlock()
}

func (c *Client) clearActiveRun(id string) {
	c.mu.Lock()
	if c.activeRun == id || id == "" {
		c.activeRun = ""
	}
	c.mu.Unlock()
}

// ActiveRunID returns the in-flight Hermes completion/run id, if any.
func (c *Client) ActiveRunID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.activeRun
}

// InterruptActive asks Hermes to hard-stop the in-flight agent (works during
// long tool calls where SSE writes are idle and disconnect alone is too late).
func (c *Client) InterruptActive(ctx context.Context) error {
	id := c.ActiveRunID()
	if id == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/runs/"+id+"/stop", nil)
	if err != nil {
		return err
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 300 && res.StatusCode != 404 && res.StatusCode != 409 {
		return fmt.Errorf("hermes stop %s", res.Status)
	}
	return nil
}

// FetchRunUsage polls run status for usage after stop/disconnect.
// Hermes exposes tokens both nested under "usage" and at the run root.
func (c *Client) FetchRunUsage(ctx context.Context, runID string) (prompt, completion int) {
	if runID == "" {
		return 0, 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v1/runs/"+runID, nil)
	if err != nil {
		return 0, 0
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, 0
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return parseRunUsage(raw)
}

func parseRunUsage(raw []byte) (prompt, completion int) {
	var parsed struct {
		InputTokens      int `json:"input_tokens"`
		OutputTokens     int `json:"output_tokens"`
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
		Usage            struct {
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return 0, 0
	}
	p := maxInt(parsed.PromptTokens, parsed.InputTokens, parsed.Usage.PromptTokens, parsed.Usage.InputTokens)
	o := maxInt(parsed.CompletionTokens, parsed.OutputTokens, parsed.Usage.CompletionTokens, parsed.Usage.OutputTokens)
	total := maxInt(parsed.TotalTokens, parsed.Usage.TotalTokens)
	if p+o == 0 && total > 0 {
		p = total
	}
	return p, o
}

func maxInt(vals ...int) int {
	m := 0
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}

// FetchRunUsageRetry polls a few times so stopped runs still bill their tokens.
func (c *Client) FetchRunUsageRetry(runID string) (prompt, completion int) {
	if runID == "" {
		return 0, 0
	}
	for i := 0; i < 4; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		p, o := c.FetchRunUsage(ctx, runID)
		cancel()
		if p+o > 0 {
			return p, o
		}
		time.Sleep(time.Duration(150*(i+1)) * time.Millisecond)
	}
	return 0, 0
}

// Chat sends a scoped turn without tools.
func (c *Client) Chat(ctx context.Context, messages []Message) (TurnResult, error) {
	return c.ChatTools(ctx, messages, nil)
}

// ChatTools sends a streaming turn. Cancelling ctx disconnects SSE and POSTs
// /v1/runs/{id}/stop so Hermes hard-interrupts even mid-tool.
func (c *Client) ChatTools(ctx context.Context, messages []Message, tools []ToolDef) (TurnResult, error) {
	// Hard wall-clock bound from remaining budget so a silent Hermes tool loop
	// cannot burn unbounded tokens before the first usage frame.
	if c.TokenBudget > 0 {
		// ~800 tokens/sec upper bound observed on long essay runs.
		sec := c.TokenBudget / 800
		if sec < 20 {
			sec = 20
		}
		if sec > 180 {
			sec = 180
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(sec)*time.Second)
		defer cancel()
	}

	model := c.Model
	if model == "" {
		model = "default"
	}
	reqBody := ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true,
	}
	if c.MaxTokens > 0 {
		reqBody.MaxTokens = c.MaxTokens
	}
	if len(tools) > 0 {
		reqBody.Tools = tools
		reqBody.ToolChoice = "auto"
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return TurnResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return TurnResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	if c.SessionID != "" {
		req.Header.Set("X-Hermes-Session-Id", c.SessionID)
	}
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return TurnResult{}, err
	}
	defer res.Body.Close()

	ct := res.Header.Get("Content-Type")
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		return TurnResult{}, fmt.Errorf("hermes http %s: %s", res.Status, truncate(string(raw), 200))
	}

	if !strings.Contains(ct, "text/event-stream") && !strings.Contains(ct, "event-stream") {
		return c.decodeNonStream(res.Body)
	}
	return c.decodeSSE(ctx, res.Body)
}

func (c *Client) decodeNonStream(r io.Reader) (TurnResult, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 4<<20))
	if err != nil {
		return TurnResult{}, err
	}
	var parsed ChatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return TurnResult{}, fmt.Errorf("hermes decode: %w body=%s", err, truncate(string(raw), 200))
	}
	if parsed.Error != nil {
		return TurnResult{}, fmt.Errorf("hermes: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return TurnResult{}, fmt.Errorf("hermes: empty choices")
	}
	msg := parsed.Choices[0].Message
	normalizeToolCalls(msg.ToolCalls)
	pt, ct := normalizeUsage(parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, parsed.Usage.TotalTokens)
	return TurnResult{
		Reply:            msg.Content,
		PromptTokens:     pt,
		CompletionTokens: ct,
		ToolCalls:        msg.ToolCalls,
		RawAssistant:     msg,
		RunID:            parsed.ID,
	}, nil
}

func (c *Client) decodeSSE(ctx context.Context, r io.Reader) (TurnResult, error) {
	var (
		runID string
		once  sync.Once
		pt, ct int
		muUsage sync.Mutex
	)
	forceStop := func() {
		once.Do(func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = c.InterruptActive(stopCtx)
			if closer, ok := r.(io.Closer); ok {
				_ = closer.Close()
			}
		})
	}
	stopWatch := context.AfterFunc(ctx, forceStop)
	defer stopWatch()

	// Poll live run usage so a mid-tool essay cannot blow past the daily cap.
	budgetDone := make(chan struct{})
	defer close(budgetDone)
	if c.TokenBudget > 0 {
		go func() {
			t := time.NewTicker(1500 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-budgetDone:
					return
				case <-ctx.Done():
					return
				case <-t.C:
					id := c.ActiveRunID()
					muUsage.Lock()
					used := pt + ct
					muUsage.Unlock()
					if id != "" {
						fp, fc := c.FetchRunUsage(context.Background(), id)
						if fp+fc > used {
							muUsage.Lock()
							pt, ct = fp, fc
							used = pt + ct
							muUsage.Unlock()
						}
					}
					if used >= c.TokenBudget {
						forceStop()
						return
					}
				}
			}
		}()
	}

	sc := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 4<<20)

	var (
		content strings.Builder
		calls   []ToolCall
	)

	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			break
		}
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			if payload == "[DONE]" {
				break
			}
			continue
		}
		var chunk ChatResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.ID != "" && runID == "" {
			runID = chunk.ID
			c.setActiveRun(runID)
		}
		if chunk.Error != nil {
			c.clearActiveRun(runID)
			return TurnResult{RunID: runID, PromptTokens: pt, CompletionTokens: ct}, fmt.Errorf("hermes: %s", chunk.Error.Message)
		}
		p2, c2 := normalizeUsage(chunk.Usage.PromptTokens, chunk.Usage.CompletionTokens, chunk.Usage.TotalTokens)
		muUsage.Lock()
		if p2+c2 > pt+ct {
			pt, ct = p2, c2
		}
		over := c.TokenBudget > 0 && pt+ct >= c.TokenBudget
		muUsage.Unlock()
		if over {
			forceStop()
			break
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if ch.Delta != nil {
			content.WriteString(ch.Delta.Content)
			if len(ch.Delta.ToolCalls) > 0 {
				calls = mergeToolCallDeltas(calls, ch.Delta.ToolCalls)
			}
		} else if ch.Message.Content != "" || len(ch.Message.ToolCalls) > 0 {
			content.WriteString(ch.Message.Content)
			if len(ch.Message.ToolCalls) > 0 {
				calls = ch.Message.ToolCalls
			}
		}
	}

	cancelled := ctx.Err() != nil
	// Always re-poll after a stop/budget cut — SSE often ends before the final
	// usage frame, which previously left ~thousands of tokens unbilled.
	if runID != "" && (cancelled || pt+ct == 0) {
		fp, fc := c.FetchRunUsageRetry(runID)
		if fp+fc > pt+ct {
			pt, ct = fp, fc
		}
	}
	c.clearActiveRun(runID)

	replyText := strings.TrimSpace(content.String())
	replyText = trimTrailingJunk(replyText)

	if err := sc.Err(); err != nil && !cancelled {
		return TurnResult{RunID: runID, PromptTokens: pt, CompletionTokens: ct, Reply: replyText}, err
	}
	if cancelled && replyText == "" && len(calls) == 0 {
		return TurnResult{RunID: runID, PromptTokens: pt, CompletionTokens: ct}, ctx.Err()
	}
	normalizeToolCalls(calls)
	msg := Message{Role: "assistant", Content: replyText, ToolCalls: calls}
	res := TurnResult{
		Reply:            replyText,
		PromptTokens:     pt,
		CompletionTokens: ct,
		ToolCalls:        calls,
		RawAssistant:     msg,
		RunID:            runID,
	}
	if cancelled {
		return res, ctx.Err()
	}
	return res, nil
}

// trimTrailingJunk drops a lone "[" / incomplete MEMORY_OPS stump left when a
// stream is cut mid-token.
func trimTrailingJunk(s string) string {
	s = strings.TrimSpace(s)
	for {
		prev := s
		s = strings.TrimRight(s, " \t\r\n")
		if strings.HasSuffix(s, "[") && !strings.HasSuffix(s, "[[") {
			// Drop a single trailing "[" (common cut mid-array / mid-link).
			s = strings.TrimSpace(s[:len(s)-1])
		}
		if idx := strings.LastIndex(strings.ToUpper(s), "MEMORY_OPS:"); idx >= 0 {
			rest := strings.TrimSpace(s[idx+len("MEMORY_OPS:"):])
			if rest == "" || rest == "[" || !strings.Contains(rest, "]") {
				s = strings.TrimSpace(s[:idx])
			}
		}
		if s == prev {
			break
		}
	}
	return strings.TrimSpace(s)
}

func normalizeUsage(prompt, completion, total int) (int, int) {
	if prompt+completion > 0 {
		return prompt, completion
	}
	if total > 0 {
		return total, 0
	}
	return 0, 0
}

func mergeToolCallDeltas(dst []ToolCall, deltas []ToolCall) []ToolCall {
	for _, d := range deltas {
		normalizeToolCalls([]ToolCall{d})
		if d.ID != "" {
			found := false
			for i := range dst {
				if dst[i].ID == d.ID {
					if d.Name != "" {
						dst[i].Name = d.Name
					}
					dst[i].Args += d.Args
					found = true
					break
				}
			}
			if !found {
				dst = append(dst, d)
			}
			continue
		}
		if len(dst) == 0 {
			dst = append(dst, d)
		} else {
			if d.Name != "" {
				dst[len(dst)-1].Name = d.Name
			}
			dst[len(dst)-1].Args += d.Args
		}
	}
	return dst
}

func normalizeToolCalls(calls []ToolCall) {
	for i := range calls {
		if calls[i].Name == "" && calls[i].Function != nil {
			calls[i].Name = calls[i].Function.Name
			calls[i].Args = calls[i].Function.Arguments
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
