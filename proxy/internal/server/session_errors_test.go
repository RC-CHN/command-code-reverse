package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/commandcode"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/keypool"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
)

func TestChatSessionRequiredErrors(t *testing.T) {
	for _, streamed := range []bool{false, true} {
		for _, phase := range []string{"http", "early", "partial"} {
			t.Run(fmt.Sprintf("%t/%s", streamed, phase), func(t *testing.T) {
				var calls atomic.Int32
				up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if phase == "http" {
						w.WriteHeader(400)
						_, _ = w.Write([]byte(`{"error":{"code":"session_id_required","message":"A valid session ID is required"}}`))
						return
					}
					if phase == "partial" {
						_, _ = w.Write([]byte("{\"type\":\"text-delta\",\"text\":\"hello\"}\n"))
					}
					_, _ = w.Write([]byte("{\"type\":\"error\",\"error\":{\"code\":\"session_id_required\",\"message\":\"A valid session ID is required\",\"statusCode\":400}}\n"))
				}))
				defer up.Close()
				cfg := testConfig()
				cfg.APIKeys = []string{"one", "two"}
				store := session.NewStore("seed")
				pool := keypool.New(commandcode.NewClient(up.URL, func() string { return "test" }, false, up.Client()), store, cfg.APIKeys, keypool.BreakerPolicy{})
				h := New(cfg, Deps{Upstream: pool, Sessions: store}, nil)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", fmt.Sprintf(`{"model":"m","stream":%t,"messages":[{"role":"user","content":"hi"}]}`, streamed)))
				status := 400
				if streamed && phase == "partial" {
					status = 200
				}
				if w.Code != status || !strings.Contains(w.Body.String(), `"code":"session_id_required"`) || w.Header().Get("Retry-After") != "" {
					t.Fatalf("session rejection lost: %d %s", w.Code, w.Body.String())
				}
				if calls.Load() != 1 {
					t.Fatal("session error rotated keys")
				}
				for _, key := range pool.Routing().Keys {
					if !key.Available {
						t.Fatal("session error opened a breaker")
					}
				}
			})
		}
	}
}

func TestFailedChatDoesNotRegisterHistory(t *testing.T) {
	for _, streamed := range []bool{false, true} {
		up := &stubUpstream{ndjson: chatNDJSON + "{\"type\":\"abort\"}\n"}
		h := New(testConfig(), Deps{Upstream: up}, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", fmt.Sprintf(`{"model":"m","stream":%t,"messages":[{"role":"user","content":"hi"}]}`, streamed)))
		root := up.gotMeta.Root
		up.ndjson = chatNDJSON
		w = httptest.NewRecorder()
		h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", `{"model":"m","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"Hello world"},{"role":"user","content":"continue"}]}`))
		if w.Code != 200 || up.gotMeta.Root == root {
			t.Fatal("failed stream registered a completed response")
		}
	}
}
