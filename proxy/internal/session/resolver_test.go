package session

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/convert"
)

func TestParallelToolResultsKeepAssistantCheckpoint(t *testing.T) {
	ctx := context.Background()
	r := NewResolver(NewStore("seed"), NewMemoryCache(128, DefaultCacheTTL))
	messages := []convert.Message{msg("user", "many parallel tools")}
	turn := r.Resolve(ctx, "caller", nil, messages)
	response := NewResponseDigest()
	assistant := msg("assistant", "")
	for i := 0; i < 100; i++ {
		id := fmt.Sprintf("tool-%d", i)
		response.Tool(id, "run", "{}")
		call := convert.ToolCall{ID: id, Type: "function"}
		call.Function.Name, call.Function.Arguments = "run", "{}"
		assistant.ToolCalls = append(assistant.ToolCalls, call)
	}
	turn.Complete(ctx, response)
	messages = append(messages, assistant)
	for i := 0; i < 100; i++ {
		m := msg("tool", "ok")
		m.ToolCallID = fmt.Sprintf("tool-%d", i)
		messages = append(messages, m)
	}
	if next := r.Resolve(ctx, "caller", nil, messages); next.Root != turn.Root {
		t.Fatal("tool batch pushed the assistant checkpoint out of the lookup window")
	}
}

func msg(role, text string) convert.Message {
	content, _ := json.Marshal(text)
	return convert.Message{Role: role, Content: content}
}

func reply(text string) *ResponseDigest {
	r := NewResponseDigest()
	r.Text(text)
	return r
}

func TestConversationRecognition(t *testing.T) {
	ctx := context.Background()
	cache := NewMemoryCache(32, DefaultCacheTTL)
	r := NewResolver(NewStore("shared-seed"), cache)
	first := []convert.Message{msg("system", "date today"), msg("user", "hello")}
	a := r.Resolve(ctx, "alice", nil, first)
	b := r.Resolve(ctx, "alice", nil, first)
	if a.Root == b.Root {
		t.Fatal("independent identical openings must start separate sessions")
	}
	a.Complete(ctx, reply("reply A"))
	b.Complete(ctx, reply("reply B"))
	for _, tc := range []struct{ response, root string }{{"reply A", a.Root}, {"reply B", b.Root}} {
		history := []convert.Message{msg("system", "date tomorrow"), msg("user", "hello"), msg("assistant", tc.response), msg("user", "continue")}
		next := r.Resolve(ctx, "alice", nil, history)
		if next.Root != tc.root {
			t.Fatal("completed transcript was not recognized")
		}
		if r.Resolve(ctx, "bob", nil, history).Root == tc.root {
			t.Fatal("identity crossed caller boundary")
		}
		next.Complete(ctx, reply("next"))
		history = append(history, msg("assistant", "next"), msg("user", "again"))
		if r.Resolve(ctx, "alice", nil, history).Root != tc.root {
			t.Fatal("longer prefix was not recognized")
		}
	}
	if len(cache.entries) > 32 {
		t.Fatal("unbounded aliases")
	}
}

func TestExplicitSessionsAreStatelessAndScoped(t *testing.T) {
	a := NewResolver(NewStore("shared"), nil)
	b := NewResolver(NewStore("shared"), nil)
	ctx := context.Background()
	h := http.Header{}
	h.Set("session-id", "conversation-1")
	x := a.Resolve(ctx, "alice", h, nil).Root
	if x != b.Resolve(ctx, "alice", h, []convert.Message{msg("user", "compacted history")}).Root {
		t.Fatal("explicit ID changed across replicas/history")
	}
	if x == b.Resolve(ctx, "bob", h, nil).Root {
		t.Fatal("explicit ID crossed caller boundary")
	}
	h.Set("CommandCode-Session-Id", "conversation-2")
	if x == a.Resolve(ctx, "alice", h, nil).Root {
		t.Fatal("preferred header ignored")
	}
	h.Set("CommandCode-Session-Id", "undefined")
	if x != a.Resolve(ctx, "alice", h, nil).Root {
		t.Fatal("valid fallback header ignored")
	}
}

func TestCanonicalResponseAndImages(t *testing.T) {
	streamed := NewResponseDigest()
	streamed.Text("hel")
	streamed.Text("lo")
	streamed.Tool("call-1", "read", `{"b":2,"a":1}`)
	m := msg("assistant", "hello")
	m.ReasoningContent = "optional thinking"
	var call convert.ToolCall
	call.ID, call.Type, call.Function.Name, call.Function.Arguments = "call-1", "function", "read", `{"a":1,"b":2}`
	m.ToolCalls = []convert.ToolCall{call}
	if digestHex(streamed.sum()) != digestHex(digestMessage(m)) {
		t.Fatal("streaming tool/text digest differs from assembled message")
	}
	m.Content = json.RawMessage(`[{"type":"text","text":"hel"},{"type":"reasoning","text":"thinking"},{"type":"text","text":"lo"}]`)
	if digestHex(streamed.sum()) != digestHex(digestMessage(m)) {
		t.Fatal("text blocks/reasoning changed digest")
	}
	a := convert.Message{Role: "user", Content: json.RawMessage(`[{"type":"text","text":"describe"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}}]`)}
	b := convert.Message{Role: "user", Content: json.RawMessage(`[{"type":"text","text":"describe"},{"type":"image_url","image_url":{"url":"data:image/png;base64,BBBB"}}]`)}
	if digestHex(digestMessage(a)) == digestHex(digestMessage(b)) {
		t.Fatal("image omitted from identity")
	}
}

func TestLRUIdleExpiryCapacityAndAmbiguity(t *testing.T) {
	ctx := context.Background()
	c := NewMemoryCache(2, 24*time.Hour)
	now := time.Now()
	c.now = func() time.Time { return now }
	remember := func(alias, root string) {
		t.Helper()
		if err := c.Remember(ctx, []string{alias}, root); err != nil {
			t.Fatal(err)
		}
	}
	lookup := func(alias string) string {
		t.Helper()
		m, err := c.Lookup(ctx, []string{alias})
		if err != nil {
			t.Fatal(err)
		}
		return m.Root
	}
	remember("A", "root-A")
	now = now.Add(23 * time.Hour)
	if lookup("A") != "root-A" {
		t.Fatal("entry expired too early")
	}
	now = now.Add(23 * time.Hour)
	if lookup("A") != "root-A" {
		t.Fatal("idle TTL was not refreshed")
	}
	remember("B", "root-B")
	now = now.Add(time.Second)
	_ = lookup("A")
	remember("C", "root-C")
	if lookup("B") != "" || lookup("A") == "" {
		t.Fatal("LRU capacity eviction incorrect")
	}
	remember("A", "another")
	m, err := c.Lookup(ctx, []string{"A", "C"})
	if err != nil || m.Root != ambiguousRoot {
		t.Fatal("ambiguous prefix fell back to shorter match")
	}
	now = now.Add(24 * time.Hour)
	if lookup("A") != "" {
		t.Fatal("idle entry survived expiration")
	}
}

func TestCompletedOnlyAndBoundedCache(t *testing.T) {
	ctx := context.Background()
	cache := NewMemoryCache(16, DefaultCacheTTL)
	r := NewResolver(NewStore("seed"), cache)
	first := []convert.Message{msg("user", "hi")}
	failed := r.Resolve(ctx, "a", nil, first)
	history := append(first, msg("assistant", "partial"), msg("user", "go"))
	if r.Resolve(ctx, "a", nil, history).Root == failed.Root {
		t.Fatal("incomplete response was registered")
	}
	for i := 0; i < 1000; i++ {
		turn := r.Resolve(ctx, "a", nil, []convert.Message{msg("user", fmt.Sprint(i))})
		turn.Complete(ctx, reply("ok"))
	}
	if len(cache.entries) != 16 {
		t.Fatal("capacity not enforced")
	}
}

func BenchmarkHistoryResolver(b *testing.B) {
	r := NewResolver(NewStore("seed"), NewMemoryCache(128, DefaultCacheTTL))
	history := []convert.Message{msg("user", "hello"), msg("assistant", "world"), msg("user", "again")}
	b.ReportAllocs()
	for b.Loop() {
		r.Resolve(context.Background(), "a", nil, history)
	}
}
