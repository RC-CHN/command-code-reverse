package metrics

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/stats"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func TestExpositionEscapingAndMonotonicCounters(t *testing.T) {
	r := New()
	label := "model\"\\\n\t中文"
	r.IncRequest(label, true, "ok")
	r.AddTokens("input", 10)
	r.AddTokens("input", -3)
	for _, cost := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, math.MaxFloat64} {
		r.ObserveCost(label, cost)
	}
	r.ObserveCost(label, .25)
	p := expfmt.NewTextParser(model.UTF8Validation)
	families, err := p.TextToMetricFamilies(strings.NewReader(r.Render()))
	if err != nil {
		t.Fatal(err)
	}
	if got := families["commandcode_proxy_requests_total"].Metric[0].Label[0].GetValue(); got != label {
		t.Fatalf("label did not round trip: %q", got)
	}
	if families["commandcode_proxy_tokens_total"].Metric[0].Counter.GetValue() != 10 {
		t.Fatal("counter decreased")
	}
	if families["commandcode_proxy_cost_microdollars_total"].Metric[0].Counter.GetValue() != 250000 {
		t.Fatal("non-finite or invalid cost recorded")
	}
	for i := 0; i < 5000; i++ {
		value := strings.Repeat("x", i%200) + time.Duration(i).String()
		r.IncRequest("m", false, value)
		r.IncUpstreamError(value)
		r.AddTokens(value, 1)
	}
	if len(r.results) > 32 || len(r.classes) > 32 || len(r.kinds) > 8 {
		t.Fatal("unbounded secondary dimensions")
	}
}

func TestOperationalHistogramAndCacheStatus(t *testing.T) {
	store := stats.New(1, 1, "instance")
	for _, d := range []time.Duration{50 * time.Millisecond, 2 * time.Second, 35 * time.Second} {
		_, r := store.Begin(context.Background(), "llm")
		r.StartedAt = time.Now().Add(-d)
		r.Finish(400, false, false)
	}
	snapshot := store.MetricsSnapshot("llm")
	if len(snapshot.Recent) != 0 || len(snapshot.Models) != 0 {
		t.Fatal("metrics copied recent history")
	}
	output := RenderOperational(ReadRuntime(time.Now().Add(-time.Minute)), session.Status{Mode: "redis", State: "fallback", LocalEntries: 3, Capacity: 8, TTLSeconds: 86400, RedisFailures: 2}, []stats.Snapshot{snapshot}, nil)
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(strings.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	h := families["commandcode_proxy_inference_duration_seconds"].Metric[0].Histogram
	if h.GetSampleCount() != 3 || h.GetSampleSum() < 37.05 || h.GetSampleSum() > 38 {
		t.Fatalf("duration units/accounting incorrect: %v", h)
	}
	previous := uint64(0)
	for _, bucket := range h.Bucket {
		if bucket.GetCumulativeCount() < previous {
			t.Fatal("histogram not cumulative")
		}
		previous = bucket.GetCumulativeCount()
	}
	if previous != 3 || h.Bucket[0].GetCumulativeCount() != 1 {
		t.Fatal("histogram bounds incorrect")
	}
	if families["commandcode_proxy_session_cache_redis_available"].Metric[0].Gauge.GetValue() != 0 {
		t.Fatal("fallback reported healthy")
	}
	if families["commandcode_proxy_session_cache_redis_errors_total"].Metric[0].Counter.GetValue() != 2 {
		t.Fatal("Redis errors lost")
	}
}
