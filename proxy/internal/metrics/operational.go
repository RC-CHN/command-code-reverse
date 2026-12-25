package metrics

import (
	"fmt"
	"runtime"
	runtimemetrics "runtime/metrics"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/keypool"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/stats"
)

// Runtime describes Go-managed memory, not resident process/container memory.
type Runtime struct {
	StartedAt     time.Time `json:"startedAt"`
	UptimeSeconds float64   `json:"uptimeSeconds"`
	HeapBytes     uint64    `json:"heapBytes"`
	RuntimeBytes  uint64    `json:"runtimeBytes"`
	Goroutines    uint64    `json:"goroutines"`
	GCCycles      uint64    `json:"gcCycles"`
	GoVersion     string    `json:"goVersion"`
}

func ReadRuntime(started time.Time) Runtime {
	samples := []runtimemetrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/memory/classes/total:bytes"},
		{Name: "/sched/goroutines:goroutines"}, {Name: "/gc/cycles/total:gc-cycles"},
	}
	runtimemetrics.Read(samples)
	return Runtime{StartedAt: started, UptimeSeconds: time.Since(started).Seconds(), HeapBytes: samples[0].Value.Uint64(), RuntimeBytes: samples[1].Value.Uint64(), Goroutines: samples[2].Value.Uint64(), GCCycles: samples[3].Value.Uint64(), GoVersion: runtime.Version()}
}

type family struct {
	name, kind, help string
	rows             strings.Builder
}

func (f *family) sample(suffix, labels string, value float64) {
	fmt.Fprintf(&f.rows, "%s%s%s %s\n", f.name, suffix, labels, strconv.FormatFloat(value, 'g', -1, 64))
}

type exposition map[string]*family

func (e exposition) family(name, kind, help string) *family {
	name = "commandcode_proxy_" + name
	if f := e[name]; f != nil {
		return f
	}
	f := &family{name: name, kind: kind, help: help}
	e[name] = f
	return f
}
func (e exposition) gauge(name, help, labels string, value float64) {
	e.family(name, "gauge", help).sample("", labels, value)
}
func (e exposition) counter(name, help, labels string, value float64) {
	e.family(name, "counter", help).sample("", labels, value)
}
func (e exposition) render() string {
	names := make([]string, 0, len(e))
	for name := range e {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		f := e[name]
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n%s", f.name, f.help, f.name, f.kind, f.rows.String())
	}
	return b.String()
}

// RenderOperational reads already collected totals; scrapes never contact an
// upstream, reserve a key, touch session TTLs or retain request labels/bodies.
func RenderOperational(rt Runtime, cache session.Status, snapshots []stats.Snapshot, routes map[string]keypool.RoutingSnapshot) string {
	e := exposition{}
	e.gauge("start_time_seconds", "Instance start time as Unix seconds.", "", float64(rt.StartedAt.Unix()))
	e.gauge("uptime_seconds", "Time since server initialization.", "", rt.UptimeSeconds)
	e.gauge("go_heap_bytes", "Bytes occupied by Go heap objects; not process RSS.", "", float64(rt.HeapBytes))
	e.gauge("go_runtime_bytes", "Memory mapped by the Go runtime; not process RSS.", "", float64(rt.RuntimeBytes))
	e.gauge("go_goroutines", "Current Go goroutines.", "", float64(rt.Goroutines))
	e.counter("go_gc_cycles_total", "Completed Go GC cycles.", "", float64(rt.GCCycles))
	e.gauge("session_cache_info", "Configured cache mode and current local observation of its state.", Labels("mode", cache.Mode, "state", cache.State), 1)
	e.gauge("session_cache_local_entries", "Resident local alias entries, including lazy expirations and Redis mirrors; not global Redis entries.", "", float64(cache.LocalEntries))
	e.gauge("session_cache_capacity", "Configured alias entry capacity per cache.", "", float64(cache.Capacity))
	e.gauge("session_cache_ttl_seconds", "Configured idle expiration for aliases.", "", cache.TTLSeconds)
	if cache.Mode == "redis" {
		available := 0.0
		if cache.State == "connected" {
			available = 1
		}
		e.gauge("session_cache_redis_available", "One after a successful Redis operation and until an observed failure; zero before verification.", "", available)
		e.gauge("session_cache_redis_last_success_timestamp_seconds", "Last successful Redis operation; zero before verification.", "", float64(cache.RedisLastSuccess))
		e.counter("session_cache_redis_errors_total", "Failed Redis operations excluding caller cancellation.", "", float64(cache.RedisFailures))
	}
	for _, s := range snapshots {
		a := s.Totals
		labels := Labels("endpoint", s.Endpoint)
		for _, result := range []struct {
			name  string
			count int64
		}{{"ok", a.Succeeded}, {"failed", a.Failed}, {"canceled", a.Canceled}} {
			e.counter("inference_requests_total", "All completed inference requests including local rejections and stream failures.", Labels("endpoint", s.Endpoint, "result", result.name), float64(result.count))
		}
		e.gauge("inference_in_flight", "Inference requests currently in progress.", labels, float64(a.InFlight))
		e.counter("inference_attempts_total", "Actual upstream key selections including retries.", labels, float64(a.Attempts))
		e.counter("inference_usage_reports_total", "Completed requests with reported token usage.", labels, float64(a.UsageReports))
		e.counter("inference_cost_reports_total", "Completed requests with reported cost including zero.", labels, float64(a.CostReports))
		e.counter("inference_cost_dollars_total", "Reported upstream cost in USD; missing or failed-response charges are not estimated.", labels, a.CostUSD)
		for _, t := range []struct {
			kind string
			n    int64
		}{{"input", a.Tokens.Input}, {"output", a.Tokens.Output}, {"cached", a.Tokens.Cached}, {"cache_write", a.Tokens.CacheWrite}, {"reasoning", a.Tokens.Reasoning}} {
			e.counter("inference_tokens_total", "Reported tokens; cached, cache_write and reasoning are detail fields, not extra total tokens.", Labels("endpoint", s.Endpoint, "kind", t.kind), float64(t.n))
		}
		h := e.family("inference_duration_seconds", "histogram", "Full inference duration including rejection, cancellation and errors; not time to first token.")
		for i, bound := range stats.DurationBoundsSeconds {
			h.sample("_bucket", Labels("endpoint", s.Endpoint, "le", strconv.FormatFloat(bound, 'g', -1, 64)), float64(a.DurationBuckets[i]))
		}
		h.sample("_bucket", Labels("endpoint", s.Endpoint, "le", "+Inf"), float64(a.Requests))
		h.sample("_count", labels, float64(a.Requests))
		h.sample("_sum", labels, float64(a.LatencyMS)/1000)
		for _, k := range s.Keys {
			kl := Labels("endpoint", s.Endpoint, "key", k.ID)
			e.gauge("key_in_flight", "Requests currently assigned to a configured key slot.", kl, float64(k.InFlight))
			e.counter("key_requests_total", "Completed requests attributed to their last selected key slot.", kl, float64(k.Requests))
			e.counter("key_attempts_total", "Upstream selections of a configured key slot.", kl, float64(k.Attempts))
			e.counter("key_cost_dollars_total", "Reported upstream cost attributed to the final key slot in USD.", kl, k.CostUSD)
		}
		for _, k := range routes[s.Endpoint].Keys {
			kl := Labels("endpoint", s.Endpoint, "key", k.ID)
			available, probing, next, retry := 0.0, 0.0, 0.0, 0.0
			if k.Available {
				available = 1
			}
			if k.Probing {
				probing = 1
			}
			if k.ID == routes[s.Endpoint].Next {
				next = 1
			}
			if k.RetryAt != nil {
				retry = float64(k.RetryAt.Unix())
			}
			e.gauge("key_available", "Local key eligibility; not verified upstream credit.", kl, available)
			e.gauge("key_probing", "Whether a half-open recovery probe currently holds the key.", kl, probing)
			e.gauge("key_next", "Read-only preview of the next key; concurrent routing may change it.", kl, next)
			e.gauge("key_retry_timestamp_seconds", "Local breaker cooldown deadline; zero when not cooling down.", kl, retry)
		}
	}
	return e.render()
}
