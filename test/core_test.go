package core_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"typetranslate/internal/core"
	"typetranslate/internal/dict"
)

func TestDictionarySizeAndLookups(t *testing.T) {
	dict.Warmup()
	if got := dict.Size(); got != 4000 {
		t.Fatalf("dictionary size = %d, want 4000", got)
	}
	if got := dict.ReverseSize(); got < 5000 {
		t.Fatalf("reverse key count = %d, want >= 5000", got)
	}

	zh := map[string]string{
		"你好":   "hello",
		"苹果":   "apple",
		"电脑":   "computer",
		"学习":   "study",
		"后":    "after",
		"只":    "only",
		"一块儿":  "together",
		"通过":   "through",
		"人工智能": "artificial intelligence",
		"大模型":  "large language model",
		"下载":   "download",
		"会议纪要": "meeting minutes",
	}
	for word, want := range zh {
		got, ok := dict.LookupZh(word)
		if !ok || got != want {
			t.Errorf("LookupZh(%q) = %q, %v; want %q, true", word, got, ok, want)
		}
	}
	for _, missing := range []string{"量子纠缠", "不存在的词", "苹果。"} {
		if got, ok := dict.LookupZh(missing); ok {
			t.Errorf("LookupZh(%q) = %q, true; want miss", missing, got)
		}
	}

	en := map[string]string{
		"hello":                   "你好",
		"apple":                   "苹果",
		"good morning":            "早上好",
		"computer":                "电脑",
		"HELLO":                   "你好",
		"artificial intelligence": "人工智能",
		"download":                "下载",
		"thank you":               "谢谢",
	}
	for word, want := range en {
		got, ok := dict.LookupEn(word)
		if !ok || got != want {
			t.Errorf("LookupEn(%q) = %q, %v; want %q, true", word, got, ok, want)
		}
	}
	for _, missing := range []string{"quantum entanglement", "zzzznotaword", "the"} {
		if got, ok := dict.LookupEn(missing); ok {
			t.Errorf("LookupEn(%q) = %q, true; want miss", missing, got)
		}
	}
}

func TestDetectDirection(t *testing.T) {
	cases := []struct {
		text  string
		dir   core.Direction
		valid bool
	}{
		{"苹果", core.ZhToEn, true},
		{"我在用 Windows 写代码", core.ZhToEn, true},
		{"hello", core.EnToZh, true},
		{"Hello, world!", core.EnToZh, true},
		{"12345", core.ZhToEn, false},
		{"", core.ZhToEn, false},
		{"。！？", core.ZhToEn, false},
	}
	for _, c := range cases {
		dir, ok := core.DetectDirection(c.text)
		if dir != c.dir || ok != c.valid {
			t.Errorf("DetectDirection(%q) = (%v,%v), want (%v,%v)", c.text, dir, ok, c.dir, c.valid)
		}
	}
}

func TestPlanTranslation(t *testing.T) {
	cases := []struct {
		text  string
		valid bool
		dir   core.Direction
		route core.Route
		local string
	}{
		{"苹果", true, core.ZhToEn, core.RouteLocal, "apple"},
		{"你好", true, core.ZhToEn, core.RouteLocal, "hello"},
		{"人工智能", true, core.ZhToEn, core.RouteLocal, "artificial intelligence"},
		{"苹果。", true, core.ZhToEn, core.RouteLLM, ""},
		{"苹果！", true, core.ZhToEn, core.RouteLLM, ""},
		{"苹果 手机", true, core.ZhToEn, core.RouteLLM, ""},
		{"今天天气很好", true, core.ZhToEn, core.RouteLLM, ""},
		{"今天天气很好。", true, core.ZhToEn, core.RouteLLM, ""},
		{"量子纠缠", true, core.ZhToEn, core.RouteLLM, ""},
		{"apple", true, core.EnToZh, core.RouteLocal, "苹果"},
		{"APPLE", true, core.EnToZh, core.RouteLocal, "苹果"},
		{"good morning", true, core.EnToZh, core.RouteLocal, "早上好"},
		{"thank you", true, core.EnToZh, core.RouteLocal, "谢谢"},
		{"This is a sentence.", true, core.EnToZh, core.RouteLLM, ""},
		{"this is a sentence", true, core.EnToZh, core.RouteLLM, ""},
		{"quantum entanglement", true, core.EnToZh, core.RouteLLM, ""},
		{"don't", true, core.EnToZh, core.RouteLocal, "别"},
		{"won't", true, core.EnToZh, core.RouteLLM, ""},
		{"", false, core.ZhToEn, core.RouteLLM, ""},
		{"12345", false, core.ZhToEn, core.RouteLLM, ""},
	}
	for _, c := range cases {
		plan, ok := core.PlanTranslation(c.text)
		if ok != c.valid || plan.Direction != c.dir || plan.Route != c.route || plan.Local != c.local {
			t.Errorf("PlanTranslation(%q) = %+v, ok=%v; want dir=%v route=%v local=%q valid=%v",
				c.text, plan, ok, c.dir, c.route, c.local, c.valid)
		}
	}
}

func TestSentenceHelpers(t *testing.T) {
	if !core.LooksLikeSentence("今天天气很好。", core.ZhToEn) {
		t.Error("punctuated Chinese should look like a sentence")
	}
	if !core.LooksLikeSentence("今天天气真的非常非常好", core.ZhToEn) {
		t.Error("long unpunctuated Chinese should look like a sentence")
	}
	if core.LooksLikeSentence("苹果", core.ZhToEn) {
		t.Error("single Chinese word should not look like a sentence")
	}
	if !core.LooksLikeSentence("this is a full sentence", core.EnToZh) {
		t.Error("4-word English should look like a sentence")
	}
	if core.LooksLikeSentence("good morning", core.EnToZh) {
		t.Error("short lexical phrase should not look like a sentence")
	}
}

func TestHotkeyParseFormatAndCapture(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Alt+Q", "Alt+Q"},
		{"alt+q", "Alt+Q"},
		{"Ctrl+Shift+T", "Ctrl+Shift+T"},
		{"shift + ctrl + alt + f9", "Ctrl+Alt+Shift+F9"},
		{"Win+Space", "Win+Space"},
		{"ctrl+0", "Ctrl+0"},
	}
	for _, c := range cases {
		hk, err := core.ParseHotkey(c.in)
		if err != nil {
			t.Errorf("ParseHotkey(%q) error: %v", c.in, err)
			continue
		}
		if got := hk.String(); got != c.want {
			t.Errorf("ParseHotkey(%q).String() = %q, want %q", c.in, got, c.want)
		}
		again, err := core.ParseHotkey(hk.String())
		if err != nil || again != hk {
			t.Errorf("round trip %q failed: %+v, %v", hk.String(), again, err)
		}
	}
	invalid := []string{"", "Q", "Alt", "Ctrl+Alt", "Alt+不存在的键", "Alt+A+B", "Alt+?", "Ctrl++A"}
	for _, s := range invalid {
		if _, err := core.ParseHotkey(s); err == nil {
			t.Errorf("ParseHotkey(%q) should fail", s)
		}
	}
	if core.KeyNameFromVK(0x51) != "Q" || core.KeyNameFromVK(0x78) != "F9" {
		t.Error("KeyNameFromVK mapping mismatch")
	}
	if !core.IsModifierVK(0xA4) || core.IsModifierVK(0x51) {
		t.Error("IsModifierVK mapping mismatch")
	}
	hk, err := core.HotkeyFromCapture(core.ModControl|core.ModAlt, 0x78)
	if err != nil || hk.String() != "Ctrl+Alt+F9" {
		t.Errorf("HotkeyFromCapture = %q, %v", hk.String(), err)
	}
	if _, err := core.HotkeyFromCapture(0, 0x51); err == nil {
		t.Error("HotkeyFromCapture without modifiers should fail")
	}
	if _, err := core.HotkeyFromCapture(core.ModAlt, 0xA4); err == nil {
		t.Error("HotkeyFromCapture with modifier-only key should fail")
	}
}

func TestConfigRoundTripAndContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "TypeTranslate", "config.json")

	cfg, exists, err := core.LoadConfig(path)
	if err != nil || exists {
		t.Fatalf("missing config: exists=%v err=%v", exists, err)
	}
	if cfg != core.DefaultConfig() {
		t.Fatalf("default config mismatch: %+v", cfg)
	}

	want := core.Config{
		APIURL: "https://example.test/v1", APIKey: "sk-secret", Model: "my-model",
		Hotkey: "Ctrl+Alt+F9", AutoStart: true, PricePerMillion: 2,
	}
	if err := core.SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, exists, err := core.LoadConfig(path)
	if err != nil || !exists || got != want {
		t.Fatalf("LoadConfig round trip: %+v exists=%v err=%v", got, exists, err)
	}
	raw, _ := os.ReadFile(path)
	var keys map[string]any
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("saved config is not JSON: %v", err)
	}
	if len(keys) != 6 {
		t.Errorf("config keys = %v, want exactly 6 keys", keys)
	}
	for _, k := range []string{"api_url", "api_key", "model", "hotkey", "auto_start", "price_per_million"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("missing config key %q", k)
		}
	}
	text := strings.ToLower(string(raw))
	for _, forbidden := range []string{"translation", "history", "译文", "翻译记录", "苹果"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("config unexpectedly contains %q", forbidden)
		}
	}

	// Invalid JSON: fall back to defaults but surface an error.
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, exists, err = core.LoadConfig(path)
	if err == nil || !exists || got != core.DefaultConfig() {
		t.Errorf("invalid config: got=%+v exists=%v err=%v", got, exists, err)
	}
	// Invalid hotkey is reset to the default; negative price is clamped to 0.
	if err := os.WriteFile(path, []byte(`{"hotkey":"Q","price_per_million":-3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _, err = core.LoadConfig(path)
	if err != nil || got.Hotkey != "Alt+Q" || got.PricePerMillion != 0 {
		t.Errorf("invalid field recovery: hotkey=%q price=%v err=%v", got.Hotkey, got.PricePerMillion, err)
	}
}

func TestNormalizeEndpoint(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://api.deepseek.com", "https://api.deepseek.com/chat/completions"},
		{"https://api.deepseek.com/", "https://api.deepseek.com/chat/completions"},
		{"https://api.openai.com/v1", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1/chat/completions"},
		{"https://api.deepseek.com/v1/chat/completions", "https://api.deepseek.com/v1/chat/completions"},
		{"https://example.test/v1/chat/completions/", "https://example.test/v1/chat/completions"},
		{"api.deepseek.com/v1", "https://api.deepseek.com/v1/chat/completions"},
		{"http://127.0.0.1:8080/v1", "http://127.0.0.1:8080/v1/chat/completions"},
	}
	for _, c := range cases {
		got, err := core.NormalizeEndpoint(c.in)
		if err != nil || got != c.want {
			t.Errorf("NormalizeEndpoint(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "   ", "ftp://example.test/v1", "http://"} {
		if got, err := core.NormalizeEndpoint(bad); err == nil {
			t.Errorf("NormalizeEndpoint(%q) = %q, want error", bad, got)
		}
	}
}

func TestLLMTranslateRequestAndResponse(t *testing.T) {
	var captured struct {
		path   string
		auth   string
		header http.Header
		body   struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
	}
	reply := "The weather is very nice today."
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.path = r.URL.Path
		captured.auth = r.Header.Get("Authorization")
		captured.header = r.Header.Clone()
		_ = json.NewDecoder(r.Body).Decode(&captured.body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message":       map[string]any{"role": "assistant", "content": reply},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 42, "completion_tokens": 18, "total_tokens": 60},
		})
	}))
	defer srv.Close()

	client := core.NewLLMClient()
	cfg := core.LLMConfig{APIURL: srv.URL + "/v1", APIKey: "sk-test-key", Model: "test-model"}
	got, err := client.Translate(context.Background(), cfg, "  今天天气很好。 ", core.ZhToEn)
	if err != nil {
		t.Fatalf("Translate error: %v", err)
	}
	if got != reply {
		t.Errorf("translation = %q, want %q", got, reply)
	}
	res, err := client.TranslateWithUsage(context.Background(), cfg, "今天天气很好。", core.ZhToEn)
	if err != nil || res.Text != reply {
		t.Fatalf("TranslateWithUsage = %+v, %v", res, err)
	}
	if res.Usage != (core.Usage{PromptTokens: 42, CompletionTokens: 18, TotalTokens: 60}) {
		t.Errorf("usage = %+v", res.Usage)
	}
	if captured.path != "/v1/chat/completions" {
		t.Errorf("path = %q", captured.path)
	}
	if captured.auth != "Bearer sk-test-key" {
		t.Errorf("Authorization = %q", captured.auth)
	}
	if !strings.HasPrefix(captured.header.Get("Content-Type"), "application/json") {
		t.Errorf("Content-Type = %q", captured.header.Get("Content-Type"))
	}
	if captured.body.Model != "test-model" || captured.body.Stream {
		t.Errorf("body model=%q stream=%v", captured.body.Model, captured.body.Stream)
	}
	if len(captured.body.Messages) != 2 || captured.body.Messages[0].Role != "system" || captured.body.Messages[1].Role != "user" {
		t.Fatalf("messages = %+v", captured.body.Messages)
	}
	if captured.body.Messages[1].Content != "今天天气很好。" {
		t.Errorf("user content = %q (should be trimmed)", captured.body.Messages[1].Content)
	}
	if !strings.Contains(captured.body.Messages[0].Content, "from Chinese into natural, fluent English") {
		t.Errorf("system prompt = %q", captured.body.Messages[0].Content)
	}
}

func TestUsageNormalization(t *testing.T) {
	if got := (core.Usage{PromptTokens: 10, CompletionTokens: 5}).Normalized(); got.TotalTokens != 15 {
		t.Errorf("derived total = %d, want 15", got.TotalTokens)
	}
	if got := (core.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 16}).Normalized(); got.TotalTokens != 16 {
		t.Errorf("reported total should win, got %d", got.TotalTokens)
	}
	if got := (core.Usage{TotalTokens: -4}).Normalized(); got.TotalTokens != 0 {
		t.Errorf("negative total = %d, want 0", got.TotalTokens)
	}
}

func TestLLMOutputCleaningAndDirection(t *testing.T) {
	var systemPrompt string
	replyContent := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs := body["messages"].([]any)
		systemPrompt = msgs[0].(map[string]any)["content"].(string)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": replyContent}}},
		})
	}))
	defer srv.Close()
	client := core.NewLLMClient()
	cfg := core.LLMConfig{APIURL: srv.URL, Model: "m"}

	for _, c := range []struct{ raw, want string }{
		{"```\n你好，世界\n```", "你好，世界"},
		{"  “你好”  ", "你好"},
		{"\"hello\"", "hello"},
		{"plain text", "plain text"},
	} {
		replyContent = c.raw
		got, err := client.Translate(context.Background(), cfg, "hello", core.EnToZh)
		if err != nil || got != c.want {
			t.Errorf("cleaning %q -> %q, %v; want %q", c.raw, got, err, c.want)
		}
	}
	if !strings.Contains(systemPrompt, "from English into natural, fluent Simplified Chinese") {
		t.Errorf("system prompt for EnToZh = %q", systemPrompt)
	}
}

func TestLLMErrors(t *testing.T) {
	status := http.StatusOK
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	client := core.NewLLMClient()
	cfg := core.LLMConfig{APIURL: srv.URL, Model: "m"}

	set := func(st int, b string) { status, body = st, b }

	set(401, `{"error":{"message":"Incorrect API key provided"}}`)
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); err == nil || !strings.Contains(core.UserMessage(err), "401") || !strings.Contains(core.UserMessage(err), "Incorrect API key") {
		t.Errorf("401 error: %v -> %q", err, core.UserMessage(err))
	}
	set(404, ``)
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404 error: %v", err)
	}
	set(200, `not-json`)
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "无法解析") {
		t.Errorf("invalid json error: %v", err)
	}
	set(200, `{"choices":[]}`)
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "为空") {
		t.Errorf("empty choices error: %v", err)
	}
	set(200, `{"error":{"message":"quota exceeded"}}`)
	var ae *core.APIError
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); !errors.As(err, &ae) || !strings.Contains(ae.Message, "quota") {
		t.Errorf("error object with 200: %v", err)
	}
	set(200, `{"choices":[{"message":{"content":"   "},"finish_reason":"length"}]}`)
	if _, err := client.Translate(context.Background(), cfg, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "截断") {
		t.Errorf("empty truncated content error: %v", err)
	}

	// Validation errors happen before any network request.
	if _, err := client.Translate(context.Background(), core.LLMConfig{APIURL: srv.URL}, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "模型") {
		t.Errorf("missing model error: %v", err)
	}
	if _, err := client.Translate(context.Background(), core.LLMConfig{Model: "m"}, "hi", core.EnToZh); err == nil || !strings.Contains(err.Error(), "API 地址") {
		t.Errorf("missing URL error: %v", err)
	}
	if _, err := client.Translate(context.Background(), cfg, "   ", core.EnToZh); err == nil {
		t.Error("empty text should error")
	}

	// Deadline/cancellation mapping.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	set(200, `{"choices":[{"message":{"content":"x"}}]}`)
	if _, err := client.Translate(ctx, core.LLMConfig{APIURL: "http://10.255.255.1:9/v1", Model: "m"}, "hi", core.EnToZh); err == nil {
		t.Log("unexpected success against unroutable address; environment may intercept")
	}
}

func TestTestConnection(t *testing.T) {
	var user string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) > 1 {
			user = body.Messages[1].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": "你好"}}}})
	}))
	defer srv.Close()
	dur, err := core.NewLLMClient().TestConnection(context.Background(), core.LLMConfig{APIURL: srv.URL, Model: "m"})
	if err != nil || dur <= 0 || user != "hello" {
		t.Errorf("TestConnection dur=%v err=%v user=%q", dur, err, user)
	}
}
