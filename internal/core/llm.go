package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// LLMConfig holds the per-request OpenAI-compatible endpoint settings.
type LLMConfig struct {
	APIURL string
	APIKey string
	Model  string
}

// ConfigError is a user-actionable configuration problem.
type ConfigError struct{ Message string }

func (e *ConfigError) Error() string { return e.Message }

// APIError is a non-2xx response or an error object returned by the endpoint.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("接口返回错误（HTTP %d）", e.Status)
	}
	return fmt.Sprintf("接口返回错误（HTTP %d）：%s", e.Status, e.Message)
}

// LLMClient is a small OpenAI-compatible chat/completions client.
type LLMClient struct {
	http *http.Client
}

// NewLLMClient creates a client with connection reuse for fast follow-up calls.
func NewLLMClient() *LLMClient {
	tr, ok := http.DefaultTransport.(*http.Transport)
	var rt *http.Transport
	if ok {
		rt = tr.Clone()
	} else {
		rt = &http.Transport{}
	}
	rt.Proxy = http.ProxyFromEnvironment
	rt.MaxIdleConns = 4
	rt.MaxIdleConnsPerHost = 2
	rt.IdleConnTimeout = 90 * time.Second
	rt.ForceAttemptHTTP2 = true
	return &LLMClient{http: &http.Client{Transport: rt, Timeout: 30 * time.Second}}
}

// NormalizeEndpoint validates the configured URL and turns a base URL into a
// chat/completions endpoint:
//
//	https://api.deepseek.com            -> https://api.deepseek.com/chat/completions
//	https://api.openai.com/v1           -> https://api.openai.com/v1/chat/completions
//	https://x/v1/chat/completions       -> unchanged
func NormalizeEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", &ConfigError{Message: "未配置 API 地址，请右键托盘图标打开设置"}
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", &ConfigError{Message: "API 地址格式无效，请在设置中检查"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", &ConfigError{Message: "API 地址必须以 http:// 或 https:// 开头"}
	}
	u.Fragment = ""
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(strings.ToLower(path), "/chat/completions") {
		path += "/chat/completions"
	}
	u.Path = path
	return u.String(), nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	Stream    bool          `json:"stream"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

// Usage reports token consumption from an OpenAI-compatible response.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Normalized returns usage with TotalTokens derived when the endpoint omits it.
func (u Usage) Normalized() Usage {
	if u.TotalTokens <= 0 && (u.PromptTokens > 0 || u.CompletionTokens > 0) {
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
	}
	if u.TotalTokens < 0 {
		u.TotalTokens = 0
	}
	return u
}

// Translation is one translated result together with its token usage.
type Translation struct {
	Text  string
	Usage Usage
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
	} `json:"error"`
	Usage Usage `json:"usage"`
}

// BuildSystemPrompt builds the translation-only instruction for a direction.
func BuildSystemPrompt(dir Direction) string {
	var src, dst string
	if dir == EnToZh {
		src, dst = "English", "natural, fluent Simplified Chinese"
	} else {
		src, dst = "Chinese", "natural, fluent English"
	}
	return fmt.Sprintf("You are a professional translation engine embedded in a typing tool. "+
		"Translate the user's text from %s into %s. "+
		"Preserve line breaks, numbers, punctuation style, URLs, placeholders and formatting. "+
		"Output only the translation, with no quotes, explanations, or notes.", src, dst)
}

// Translate sends text to the configured OpenAI-compatible endpoint and
// returns the translated text. Nothing is persisted.
func (c *LLMClient) Translate(ctx context.Context, cfg LLMConfig, text string, dir Direction) (string, error) {
	res, err := c.TranslateWithUsage(ctx, cfg, text, dir)
	return res.Text, err
}

// TranslateWithUsage is Translate plus the token usage reported by the API.
// Endpoints that do not return usage yield a zero Usage.
func (c *LLMClient) TranslateWithUsage(ctx context.Context, cfg LLMConfig, text string, dir Direction) (Translation, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Translation{}, errors.New("没有可翻译的内容")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return Translation{}, &ConfigError{Message: "未配置模型名称，请右键托盘图标打开设置"}
	}
	endpoint, err := NormalizeEndpoint(cfg.APIURL)
	if err != nil {
		return Translation{}, err
	}

	body := chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: BuildSystemPrompt(dir)},
			{Role: "user", Content: text},
		},
		Stream:    false,
		MaxTokens: 2048,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Translation{}, fmt.Errorf("构造请求失败：%w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Translation{}, &ConfigError{Message: "API 地址格式无效，请在设置中检查"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "TypeTranslate/1.0")
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Translation{}, errors.New("请求超时，请检查网络或接口地址")
		}
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			return Translation{}, context.Canceled
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return Translation{}, errors.New("请求超时，请检查网络或接口地址")
		}
		return Translation{}, fmt.Errorf("无法连接接口，请检查网络或 API 地址（%s）", compactNetError(err))
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if readErr != nil {
		return Translation{}, fmt.Errorf("读取接口响应失败：%w", readErr)
	}

	var parsed chatResponse
	parseErr := json.Unmarshal(raw, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := ""
		if parseErr == nil && parsed.Error != nil {
			msg = strings.TrimSpace(parsed.Error.Message)
		}
		if msg == "" {
			msg = statusHint(resp.StatusCode)
		}
		return Translation{}, &APIError{Status: resp.StatusCode, Message: truncateRunes(msg, 140)}
	}
	if parseErr != nil {
		// Some proxies return an error object with HTTP 200.
		return Translation{}, errors.New("接口返回格式无法解析，请确认地址是 OpenAI 兼容的 /chat/completions 接口")
	}
	if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
		return Translation{}, &APIError{Status: resp.StatusCode, Message: truncateRunes(strings.TrimSpace(parsed.Error.Message), 140)}
	}
	if len(parsed.Choices) == 0 {
		return Translation{}, errors.New("接口返回内容为空，请检查模型名称或接口地址")
	}
	content := cleanTranslationOutput(parsed.Choices[0].Message.Content)
	if content == "" {
		if parsed.Choices[0].FinishReason == "length" {
			return Translation{}, errors.New("模型输出为空或被截断，请检查模型是否支持该接口")
		}
		return Translation{}, errors.New("接口返回内容为空，请检查模型名称或接口地址")
	}
	return Translation{Text: content, Usage: parsed.Usage.Normalized()}, nil
}

// TestConnection performs a real, minimal translation request using the given
// settings and reports how long it took.
func (c *LLMClient) TestConnection(ctx context.Context, cfg LLMConfig) (time.Duration, error) {
	start := time.Now()
	_, err := c.Translate(ctx, cfg, "hello", EnToZh)
	return time.Since(start), err
}

// UserMessage converts an internal error into a concise Chinese message for
// display in the tray balloon.
func UserMessage(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "已取消"
	}
	var ce *ConfigError
	if errors.As(err, &ce) {
		return ce.Message
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return truncateRunes(ae.Error(), 80)
	}
	return truncateRunes(err.Error(), 80)
}

func statusHint(status int) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "API Key 无效或无权限"
	case http.StatusNotFound:
		return "接口地址不存在，请检查 API 地址"
	case http.StatusTooManyRequests:
		return "请求过于频繁或额度不足"
	case http.StatusBadRequest:
		return "请求参数有误，请检查模型名称"
	}
	if status >= 500 {
		return "服务暂时不可用，请稍后重试"
	}
	return "请求失败"
}

func compactNetError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	msg := err.Error()
	msg = strings.ReplaceAll(msg, "dial tcp ", "")
	return truncateRunes(msg, 60)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

// cleanTranslationOutput trims whitespace, markdown fences and accidental
// wrapping quotes around the whole answer.
func cleanTranslationOutput(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") && strings.HasSuffix(s, "```") && len(s) > 6 {
		inner := strings.TrimSuffix(s[3:], "```")
		if idx := strings.IndexByte(inner, '\n'); idx >= 0 {
			inner = inner[idx+1:]
		}
		s = strings.TrimSpace(inner)
	}
	pairs := [][2]string{{`"`, `"`}, {"“", "”"}, {"「", "」"}}
	for _, p := range pairs {
		if strings.HasPrefix(s, p[0]) && strings.HasSuffix(s, p[1]) && len(s) > len(p[0])+len(p[1]) {
			inner := s[len(p[0]) : len(s)-len(p[1])]
			if !strings.Contains(inner, p[0]) && !strings.Contains(inner, p[1]) {
				s = strings.TrimSpace(inner)
			}
		}
	}
	return s
}
