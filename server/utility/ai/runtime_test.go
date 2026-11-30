package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testConnection(t *testing.T, reply func(chatRequest) message) {
	t.Helper()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected outbound request %s %s", r.Method, r.URL.Path)
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Model != "test-model" {
			t.Errorf("unexpected model %q", req.Model)
		}
		msg := reply(req)
		msg.Role = "assistant"
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}, "usage": map[string]any{"total_tokens": 15}})
	}))
	t.Cleanup(h.Close)
	setTestEndpoint(t, h.URL+"/v1")
}

func setTestEndpoint(t *testing.T, base string) {
	t.Helper()
	t.Setenv("XYGO_AI_CONFIG_FILE", filepath.Join(t.TempDir(), "ai.json"))
	if err := SaveConnection(Settings{Enabled: true, BaseURL: base, Model: "test-model", TimeoutSeconds: 2}, "test-key", false); err != nil {
		t.Fatal(err)
	}
}

func addTestTool(t *testing.T, tool Tool) {
	t.Helper()
	RegisterTool(tool)
	t.Cleanup(func() { registry.Lock(); defer registry.Unlock(); delete(registry.tools, tool.Name) })
}

func requested(id, name, args string) toolCall {
	call := toolCall{Type: "function", ID: id}
	call.Function.Name = name
	call.Function.Arguments = args
	return call
}

func TestAskThroughPublicAPI(t *testing.T) {
	ctx := context.Background()
	var invoked atomic.Int32
	var revoked atomic.Bool
	main := Tool{Module: "runtime_test", Name: "test_paid", Description: "count", Parameters: map[string]Parameter{"day": {Type: "string", Enum: []string{"yesterday"}, Required: true}},
		Authorize: func(context.Context) bool { return true },
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			if ctx.Err() != nil || args["day"] != "yesterday" {
				t.Errorf("unexpected call %v", args)
			}
			invoked.Add(1)
			return 0, nil
		}}
	addTestTool(t, main)
	restricted := main
	restricted.Name = "test_restricted"
	restricted.Authorize = func(context.Context) bool { return !revoked.Load() }
	addTestTool(t, restricted)
	sibling := main
	sibling.Module = "runtime_other"
	sibling.Name = "test_other"
	addTestTool(t, sibling)
	if !slices.Contains(Modules(ctx), main.Module) {
		t.Fatal("available module missing")
	}
	testConnection(t, func(req chatRequest) message {
		if len(req.Messages) == 2 {
			if len(req.Tools) != 2 || req.Tools[0].Function.Name != main.Name || req.Tools[1].Function.Name != restricted.Name {
				t.Errorf("wrong tool exposure: %+v", req.Tools)
			}
			revoked.Store(true)
			return message{ToolCalls: []toolCall{
				requested("1", main.Name, `{"day":"yesterday"}`),
				requested("2", main.Name, `{"day":"yesterday","store":101}`),
				requested("3", restricted.Name, `{"day":"yesterday"}`),
				requested("4", sibling.Name, `{"day":"yesterday"}`),
			}}
		}
		if len(req.Tools) != 1 || req.Tools[0].Function.Name != main.Name {
			t.Errorf("revoked tool exposed: %+v", req.Tools)
		}
		if len(req.Messages) != 7 || req.Messages[3].Role != "tool" || req.Messages[3].ToolCallID != "1" || !strings.Contains(req.Messages[3].Content, `"data":0`) {
			t.Errorf("missing result: %+v", req.Messages)
		}
		return message{Content: "invented count 999"}
	})
	answer, err := Ask(ctx, main.Module, "昨天成交多少，还有多少待发？")
	if err != nil {
		t.Fatal(err)
	}
	if invoked.Load() != 1 || len(answer.Results) != 4 || strings.Contains(answer.Text, "999") {
		t.Fatalf("unexpected answer %+v and invocation count %d", answer, invoked.Load())
	}
	if answer.Results[0].Error != "" || string(answer.Results[0].Data.(json.RawMessage)) != "0" {
		t.Fatalf("zero count lost: %+v", answer.Results[0])
	}
	for _, r := range answer.Results[1:] {
		if r.Error == "" || r.Data != nil {
			t.Errorf("expected failed result %+v", r)
		}
	}
}

func TestNoToolsOrNoCalls(t *testing.T) {
	ctx := context.Background()
	t1 := Tool{Module: "no_tool", Name: "test_denied", Description: "denied", Authorize: func(context.Context) bool { return false }, Handler: func(context.Context, map[string]any) (any, error) { panic("never") }}
	addTestTool(t, t1)
	if slices.Contains(Modules(ctx), t1.Module) {
		t.Fatal("unauthorized module listed")
	}
	if _, err := Ask(ctx, t1.Module, "query"); err == nil {
		t.Fatal("unauthorized Ask succeeded")
	}
	t1.Name = "test_no_call"
	t1.Authorize = func(context.Context) bool { return true }
	addTestTool(t, t1)
	testConnection(t, func(req chatRequest) message { return message{Content: "invented 999"} })
	answer, err := Ask(ctx, t1.Module, "undefined metric")
	if err != nil || len(answer.Results) != 0 || strings.Contains(answer.Text, "999") {
		t.Fatalf("ungrounded reply: %+v %v", answer, err)
	}
	if err := Probe(ctx); err == nil {
		t.Fatal("text-only model passed tool test")
	}
	if generated, err := Generate(ctx, "write a phrase"); err != nil || generated != "invented 999" {
		t.Fatalf("Generate: %s %v", generated, err)
	}
}

func TestProbeActualRoundTrip(t *testing.T) {
	testConnection(t, func(req chatRequest) message {
		last := req.Messages[len(req.Messages)-1]
		if last.Role == "user" {
			return message{ToolCalls: []toolCall{requested("probe", "connection_test", "{}")}}
		}
		var result struct{ Data struct{ Receipt string } }
		if err := json.Unmarshal([]byte(last.Content), &result); err != nil {
			t.Error(err)
		}
		if len(result.Data.Receipt) != 24 {
			t.Errorf("absent receipt %q", result.Data.Receipt)
		}
		return message{Content: result.Data.Receipt}
	})
	if err := Probe(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestScalarValidation(t *testing.T) {
	t1 := Tool{Parameters: map[string]Parameter{"q": {Type: "string", Enum: []string{"abc"}, Required: true}, "n": {Type: "integer"}, "ok": {Type: "boolean"}}}
	args, err := t1.arguments(`{"q":"abc","n":7,"ok":false}`)
	if err != nil || !reflect.DeepEqual(args, map[string]any{"q": "abc", "n": int64(7), "ok": false}) {
		t.Fatalf("%v %v", args, err)
	}
	for _, s := range []string{`{}`, `null`, `[]`, `{"q":"wrong"}`, `{"q":"abc","n":4.5}`, `{"q":"abc","ok":null}`, `{"q":"abc","n":"7"}`, `{"q":"abc","id":1}`} {
		if _, err := t1.arguments(s); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

func TestUpstreamErrorsAndRedirects(t *testing.T) {
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect followed") }))
	defer dest.Close()
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusUnauthorized} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", dest.URL)
			w.WriteHeader(status)
			w.Write([]byte("private error detail"))
		}))
		setTestEndpoint(t, s.URL)
		_, err := Generate(context.Background(), "prompt")
		s.Close()
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "test-key") {
			t.Fatalf("unexpected error %v", err)
		}
	}
}

func TestRegistrationErrorsAndHandlerFailure(t *testing.T) {
	tool := Tool{Module: "register_test", Name: "test_declaration", Description: "testing", Authorize: func(context.Context) bool { return true }, Handler: func(context.Context, map[string]any) (any, error) {
		return nil, errors.New("internal sensitive detail")
	}}
	addTestTool(t, tool)
	checkPanic := func(v Tool) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Error("invalid registration succeeded")
			}
		}()
		RegisterTool(v)
	}
	checkPanic(tool)
	bad := tool
	bad.Name = "bad_declaration"
	bad.Authorize = nil
	checkPanic(bad)
	r := invoke(context.Background(), tool.Module, map[string]Tool{tool.Name: tool}, requested("1", tool.Name, "{}"))
	if r.Error == "" || strings.Contains(r.Error, "sensitive") || r.Data != nil {
		t.Fatalf("%+v", r)
	}
}

func TestToolTimeoutLeavesSiblingUsable(t *testing.T) {
	slow := Tool{Module: "timed_query", Name: "test_timeout", Description: "query", Authorize: func(context.Context) bool { return true },
		Handler: func(ctx context.Context, _ map[string]any) (any, error) { <-ctx.Done(); return nil, ctx.Err() }}
	addTestTool(t, slow)
	fast := slow
	fast.Name = "test_quick"
	fast.Handler = func(ctx context.Context, _ map[string]any) (any, error) { return 13, ctx.Err() }
	addTestTool(t, fast)
	testConnection(t, func(req chatRequest) message {
		if len(req.Messages) == 2 {
			return message{ToolCalls: []toolCall{requested("a", slow.Name, "{}"), requested("b", fast.Name, "{}")}}
		}
		return message{Content: "summary"}
	})
	ctx, stop := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer stop()
	answer, err := Ask(ctx, slow.Module, "composite")
	if err != nil || len(answer.Results) != 2 || answer.Results[0].Error == "" || answer.Results[1].Error != "" {
		t.Fatalf("expected independent results: %+v %v", answer, err)
	}
}

func TestBoundedLoop(t *testing.T) {
	var runs atomic.Int32
	tool := Tool{Module: "loop_test", Name: "test_loop", Description: "query", Authorize: func(context.Context) bool { return true }, Handler: func(context.Context, map[string]any) (any, error) { return runs.Add(1), nil }}
	addTestTool(t, tool)
	testConnection(t, func(req chatRequest) message {
		return message{ToolCalls: []toolCall{requested(strconv.Itoa(len(req.Messages)), tool.Name, "{}")}}
	})
	answer, err := Ask(context.Background(), tool.Module, "repeat")
	if err != nil || runs.Load() != maxToolRounds || len(answer.Results) != maxToolRounds || answer.Text == "" {
		t.Fatalf("loop not bounded: %+v %v", answer, err)
	}
}
