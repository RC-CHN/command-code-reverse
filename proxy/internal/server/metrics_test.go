package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/metrics"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func TestMetricsAccountForAllInferenceOutcomesWithoutDashboard(t *testing.T) {
	for _, dashboard := range []bool{false, true} {
		t.Run(fmt.Sprint(dashboard), func(t *testing.T) {
			cfg := testConfig()
			cfg.DashboardEnabled = dashboard
			registry := metrics.New()
			up := &stubUpstream{ndjson: chatNDJSON}
			h := New(cfg, Deps{Upstream: up, Metrics: registry}, registry.Render)
			// Authentication rejection, malformed JSON, success and HTTP-200 stream failure.
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{}`)))
			h.ServeHTTP(httptest.NewRecorder(), authedReq(t, "POST", "/v1/chat/completions", `{`))
			h.ServeHTTP(httptest.NewRecorder(), authedReq(t, "POST", "/v1/chat/completions", `{"model":"m","messages":[{"role":"user","content":"PRIVATE_PROMPT"}]}`))
			up.ndjson = "{\"type\":\"text-delta\",\"id\":\"t\",\"text\":\"partial\"}\n"
			w := httptest.NewRecorder()
			h.ServeHTTP(w, authedReq(t, "POST", "/v1/chat/completions", `{"model":"m","stream":true,"messages":[{"role":"user","content":"PRIVATE_PROMPT"}]}`))
			if w.Code != 200 || !strings.Contains(w.Body.String(), "upstream_truncated") {
				t.Fatalf("unexpected stream failure: %d %s", w.Code, w.Body.String())
			}
			h.ServeHTTP(httptest.NewRecorder(), authedReq(t, "POST", "/v1/systemone", `{`))
			scraped := dashboardGet(h, "/metrics", "")
			if scraped.Code != 200 || scraped.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("scrape unavailable")
			}
			parser := expfmt.NewTextParser(model.UTF8Validation)
			families, err := parser.TextToMetricFamilies(strings.NewReader(scraped.Body.String()))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range families["commandcode_proxy_inference_requests_total"].Metric {
				labels := map[string]string{}
				for _, l := range m.Label {
					labels[l.GetName()] = l.GetValue()
				}
				expected := 0.0
				if labels["endpoint"] == "llm" {
					if labels["result"] == "ok" {
						expected = 1
					}
					if labels["result"] == "failed" {
						expected = 3
					}
				}
				if labels["endpoint"] == "jev" && labels["result"] == "failed" {
					expected = 1
				}
				if m.Counter.GetValue() != expected {
					t.Fatalf("accounting %v = %v, want %v", labels, m.Counter.GetValue(), expected)
				}
			}
			for _, m := range families["commandcode_proxy_inference_duration_seconds"].Metric {
				want := uint64(4)
				if m.Label[0].GetValue() == "jev" {
					want = 1
				}
				if m.Histogram.GetSampleCount() != want {
					t.Fatal("duration omitted failure")
				}
			}
			if families["commandcode_proxy_inference_in_flight"].Metric[0].Gauge.GetValue() != 0 {
				t.Fatal("inflight leaked")
			}
			for _, secret := range []string{"PRIVATE_PROMPT", "pool-key", "proxy-key", "partial"} {
				if strings.Contains(scraped.Body.String(), secret) {
					t.Fatal("scrape exposed request data")
				}
			}
			if !dashboard && dashboardGet(h, "/dashboard/api/stats", "").Code != http.StatusNotFound {
				t.Fatal("metrics exposed dashboard")
			}
		})
	}
}
