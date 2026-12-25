// Package keypool implements the upstream key pool: fill-first selection
// with a per-key circuit breaker. Fill-first saturates key[0] until it is
// limited or broken, then spills to the next key — maximizing per-key
// session continuity and therefore prefix cache hits.
package keypool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/commandcode"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/session"
	"github.com/RC-CHN/command-code-reverse/proxy/internal/stats"
)

// GenerateClient is the slice of commandcode.Client the pool needs
// (satisfied by *commandcode.Client; mocked in tests).
type GenerateClient interface {
	Generate(ctx context.Context, creds commandcode.Credentials, req *commandcode.GenerateRequest) (io.ReadCloser, error)
}

// BreakerPolicy tunes the circuit breaker.
type BreakerPolicy struct {
	CreditsTTL   time.Duration    // insufficient credits / dead key (default 1h)
	RateLimitTTL time.Duration    // 429 without server guidance (default 1m)
	Now          func() time.Time // test hook
}

func (p *BreakerPolicy) withDefaults() BreakerPolicy {
	out := *p
	if out.CreditsTTL == 0 {
		out.CreditsTTL = time.Hour
	}
	if out.RateLimitTTL == 0 {
		out.RateLimitTTL = time.Minute
	}
	if out.Now == nil {
		out.Now = time.Now
	}
	return out
}

type keyState struct {
	key        string
	id         string
	reason     string    // fixed breaker classification, never upstream error text
	openUntil  time.Time // breaker open until this instant
	probing    bool      // one half-open probe is already in flight
	generation uint64    // invalidates results from requests admitted before a transition
}

// keyLease ties a request outcome to the breaker state that admitted it.
// A late response from an older generation cannot undo a newer decision.
type keyLease struct {
	state      *keyState
	generation uint64
}

// UnavailableError means every pooled key is either circuit-open or already
// running its single half-open probe. RetryAfter is the earliest useful time
// for a caller to try the pool again.
type UnavailableError struct {
	KeyCount   int
	RetryAfter time.Duration
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("keypool: all %d keys are temporarily unavailable", e.KeyCount)
}

// Pool is a fill-first key selector with circuit breaking.
// It satisfies server.Upstream.
type Pool struct {
	client    GenerateClient
	sessions  *session.Store
	policy    BreakerPolicy
	systemOne bool

	mu   sync.Mutex
	keys []*keyState
}

// New builds a pool over keys (fill-first order).
func New(client GenerateClient, sessions *session.Store, keys []string, policy BreakerPolicy) *Pool {
	p := &Pool{
		client:   client,
		sessions: sessions,
		policy:   policy.withDefaults(),
	}
	for i, k := range keys {
		p.keys = append(p.keys, &keyState{key: k, id: stats.KeyID(i)})
	}
	return p
}

// Generate picks a key (fill-first, skipping open breakers) and starts an
// upstream stream. Passthrough hints bypass the pool entirely (no breaker).
// meta carries conversation + trace identity so session IDs stay stable
// within a conversation and retries share one trace ID.
func (p *Pool) Generate(ctx context.Context, hint string, meta commandcode.CallMeta, req *commandcode.GenerateRequest) (io.ReadCloser, error) {
	return withKey(ctx, p, hint, func(key string) (io.ReadCloser, error) {
		return p.generate(ctx, key, meta, req)
	})
}

// withKey shares selection/rotation and generation-safe leases across APIs.
// Each API owns its own Pool, so no breaker state is shared between them.
func withKey[T any](ctx context.Context, p *Pool, hint string, call func(string) (T, error)) (T, error) {
	var zero T
	if hint != "" {
		// Passthrough mode: downstream supplied its own key; no pooling.
		stats.SelectKey(ctx, "passthrough")
		body, err := call(hint)
		if err != nil {
			stats.AttemptFailed(ctx)
		}
		return body, err
	}

	attempted := make(map[*keyState]bool, len(p.keys))
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		ks, unavailable := p.acquireCandidate(attempted)
		if ks == nil {
			if lastErr != nil {
				return zero, lastErr
			}
			return zero, unavailable
		}
		attempted[ks.state] = true

		stats.SelectKey(ctx, ks.state.id)
		body, err := call(ks.state.key)
		if err == nil {
			p.reportSuccess(ks)
			return body, nil
		}
		stats.AttemptFailed(ctx)
		lastErr = err
		if !p.reportFailure(ks, err) {
			// Non-key-specific failure (network, cancel): no point rotating.
			return zero, lastErr
		}
		slog.Warn("keypool: key failed, spilling to next",
			"keyId", ks.state.id, "systemOne", p.systemOne)
	}
}

// RouteStatus describes local eligibility only, not verified upstream credit.
// ID is a configuration slot; no credential bytes are exposed to the panel.
type RouteStatus struct {
	Reason    string     `json:"reason,omitempty"`
	ID        string     `json:"id"`
	Available bool       `json:"available"`
	Probing   bool       `json:"probing"`
	RetryAt   *time.Time `json:"retryAt,omitempty"`
}

type RoutingSnapshot struct {
	Next string        `json:"next"`
	Keys []RouteStatus `json:"keys"`
}

// Routing previews fill-first selection without reserving or probing a key.
func (p *Pool) Routing() RoutingSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.policy.Now()
	out := RoutingSnapshot{Keys: make([]RouteStatus, 0, len(p.keys))}
	for _, k := range p.keys {
		state := RouteStatus{ID: k.id, Available: !k.probing && !now.Before(k.openUntil), Probing: k.probing, Reason: k.reason}
		if now.Before(k.openUntil) {
			retry := k.openUntil
			state.RetryAt = &retry
		}
		if out.Next == "" && state.Available {
			out.Next = k.id
		}
		out.Keys = append(out.Keys, state)
	}
	return out
}

// generate aligns account-scoped project headers with the body without
// mutating the caller's request (which can be shared by retries/callers).
func (p *Pool) generate(ctx context.Context, key string, meta commandcode.CallMeta, req *commandcode.GenerateRequest) (io.ReadCloser, error) {
	wire := *req
	wire.Config.WorkingDir = p.sessions.ProjectPath(key, meta.Root)
	wire.Config.Environment = "linux"
	return p.client.Generate(ctx, p.creds(key, meta), &wire)
}

// acquireCandidate returns the first usable, not-yet-attempted key. Once an
// open breaker expires, exactly one request is admitted as its half-open
// probe; concurrent requests skip that key until the probe completes.
func (p *Pool) acquireCandidate(attempted map[*keyState]bool) (*keyLease, *UnavailableError) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.policy.Now()
	for _, ks := range p.keys {
		if attempted[ks] || ks.probing || now.Before(ks.openUntil) {
			continue
		}
		if !ks.openUntil.IsZero() {
			ks.probing = true
			ks.generation++
		}
		return &keyLease{state: ks, generation: ks.generation}, nil
	}

	var retryAfter time.Duration
	for _, ks := range p.keys {
		if remaining := ks.openUntil.Sub(now); remaining > 0 && (retryAfter == 0 || remaining < retryAfter) {
			retryAfter = remaining
		}
	}
	if retryAfter == 0 {
		retryAfter = time.Second
	}
	return nil, &UnavailableError{KeyCount: len(p.keys), RetryAfter: retryAfter}
}

// reportFailure opens the breaker according to the failure class and
// reports whether rotating to the next key makes sense.
func (p *Pool) reportFailure(ks *keyLease, err error) (rotate bool) {
	var ae *commandcode.APIError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		p.releaseProbe(ks)
		return false
	case errors.As(err, &ae) && ae.IsRequestTooLarge():
		p.close(ks)
		return false
	case errors.As(err, &ae) && ae.IsZDRUnavailable():
		p.close(ks)
		return false
	case errors.As(err, &ae) && ae.IsSpendCapExceeded():
		// Caps may be organization-wide or model-specific. Preserve the
		// key and surface the policy limit without rotating accounts.
		p.close(ks)
		return false
	case errors.As(err, &ae) && ae.IsInsufficientCredits():
		p.open(ks, p.policy.CreditsTTL, "insufficient_credits")
	case errors.As(err, &ae) && ae.IsRateLimited():
		ttl := p.policy.RateLimitTTL
		if ae.RetryAfter > 0 {
			ttl = ae.RetryAfter
		}
		p.open(ks, ttl, "rate_limited")
	case errors.As(err, &ae) && ae.IsModelNotInPlan():
		// Tier mismatch, not a key problem: keep the key healthy, but a
		// higher-tier pooled key may succeed, so rotating is worthwhile.
		p.close(ks)
		return true
	case errors.As(err, &ae) && ae.IsModelNotRecognized():
		// Unknown model ID: no pooled key will serve it either.
		p.close(ks)
		return false
	case p.systemOne && errors.As(err, &ae) && ae.Status == 403 && !ae.HasCode("authentication_error") && !ae.HasCode("invalid_api_key"):
		// An unexplained provider permission denial is not proof of a bad key.
		p.close(ks)
		return false
	case errors.As(err, &ae) && (ae.Status == 401 || ae.Status == 403):
		p.open(ks, p.policy.CreditsTTL, "auth_rejected")
	case errors.As(err, &ae) && ae.Status >= 400 && ae.Status < 500:
		p.close(ks)
		return false // request-shape problem; rotating won't help
	default:
		// 5xx and transport failures describe the upstream service/path, not
		// a bad account. Surface the original failure without poisoning this
		// key or multiplying one global outage across every pooled key.
		p.close(ks)
		return false
	}
	return true
}

func (p *Pool) reportSuccess(ks *keyLease) {
	p.close(ks)
}

func (p *Pool) close(lease *keyLease) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ks := lease.state
	if ks.generation != lease.generation {
		return
	}
	ks.openUntil = time.Time{}
	ks.reason = ""
	ks.probing = false
}

func (p *Pool) releaseProbe(lease *keyLease) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if lease.state.generation == lease.generation {
		lease.state.probing = false
	}
}

func (p *Pool) open(lease *keyLease, ttl time.Duration, reason string) {
	p.mu.Lock()
	ks := lease.state
	if ks.generation != lease.generation {
		p.mu.Unlock()
		return
	}
	ks.openUntil = p.policy.Now().Add(ttl)
	ks.reason = reason
	ks.probing = false
	ks.generation++
	p.mu.Unlock()

	slog.Warn("keypool: circuit opened",
		"keyId", ks.id, "reason", reason, "openFor", ttl, "systemOne", p.systemOne)
}

// creds builds per-request upstream credentials for a key. Session identity
// derives from (key, conversation root): stable within a conversation, fresh
// across conversations, and re-rolled when a spill changes accounts. The
// trace ID passes through so retry attempts share one trace.
func (p *Pool) creds(key string, meta commandcode.CallMeta) commandcode.Credentials {
	return commandcode.Credentials{
		APIKey:      key,
		SessionID:   p.sessions.SessionID(key, meta.Root),
		ProjectSlug: p.sessions.ProjectSlug(key, meta.Root),
		TraceID:     meta.TraceID,
	}
}

// prefix returns a log-safe key prefix.
func prefix(key string) string {
	if len(key) <= 8 {
		return key
	}
	return key[:8]
}

// Snapshot exposes breaker state for metrics/debugging.
func (p *Pool) Snapshot() []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]map[string]any, 0, len(p.keys))
	for _, ks := range p.keys {
		out = append(out, map[string]any{
			"keyPrefix": prefix(ks.key),
			"broken":    p.policy.Now().Before(ks.openUntil),
			"probing":   ks.probing,
		})
	}
	return out
}
