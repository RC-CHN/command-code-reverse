package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/alicebob/miniredis/v2"
)

func TestChatConversationIdentityAcrossResponseModes(t *testing.T) {
	for _, firstStream := range []bool{false, true} {
		for _, nextStream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%t/%t", firstStream, nextStream), func(t *testing.T) {
				up := &stubUpstream{ndjson: chatNDJSON}
				h := New(testConfig(), Deps{Upstream: up}, nil)
				first := fmt.Sprintf(`{"model":"m","stream":%t,"messages":[{"role":"user","content":"hi"}]}`, firstStream)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", first))
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
				root, thread := up.gotMeta.Root, up.gotReq.ThreadID
				next := fmt.Sprintf(`{"model":"other-model","stream":%t,"messages":[{"role":"system","content":"new system"},{"role":"user","content":"hi"},{"role":"assistant","content":"Hello world"},{"role":"user","content":"continue"}]}`, nextStream)
				w = httptest.NewRecorder()
				h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", next))
				if w.Code != 200 || up.gotMeta.Root != root || up.gotReq.ThreadID != thread {
					t.Fatalf("history not recognized: %d %s", w.Code, w.Body.String())
				}
				w = httptest.NewRecorder()
				h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", first))
				if up.gotMeta.Root == root {
					t.Fatal("new identical opening reused previous conversation")
				}
			})
		}
	}
}

func TestChatSessionSharedAcrossPods(t *testing.T) {
	m := miniredis.RunT(t)
	var first string
	for i := 0; i < 2; i++ {
		cfg := testConfig()
		store := session.NewStore("shared-seed")
		remote, err := session.NewRedisCache("redis://"+m.Addr(), "pods", 128, 24*time.Hour, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		shared := session.NewSharedCache(context.Background(), remote, 128, 24*time.Hour, time.Second, time.Hour)
		t.Cleanup(func() { _ = shared.Close() })
		up := &stubUpstream{ndjson: chatNDJSON}
		h := New(cfg, Deps{Upstream: up, Sessions: store, Conversations: session.NewResolver(store, shared)}, nil)
		body := `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`
		if i == 1 {
			body = `{"model":"m","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"Hello world"},{"role":"user","content":"continue"}]}`
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", body))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		if i == 0 {
			first = up.gotReq.ThreadID
		} else if first != up.gotReq.ThreadID {
			t.Fatal("separate Pod did not recover shared identity")
		}
	}
}

func TestChatExplicitSessionSurvivesRecreatedHandler(t *testing.T) {
	var first string
	for i := 0; i < 2; i++ {
		cfg := testConfig()
		cfg.SessionSeed = "shared-secret"
		up := &stubUpstream{ndjson: chatNDJSON}
		h := New(cfg, Deps{Upstream: up}, nil)
		req := authedReq(t, "POST", "/v1/chat/completions", fmt.Sprintf(`{"model":"m","messages":[{"role":"user","content":"history %d"}]}`, i))
		req.Header.Set("session-id", "client-conversation")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		if i == 0 {
			first = up.gotReq.ThreadID
		} else if first != up.gotReq.ThreadID {
			t.Fatal("explicit session changed across handlers")
		}
	}
}
