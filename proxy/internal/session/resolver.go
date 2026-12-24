package session

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"net/http"
	"strings"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/convert"
)

const maxCandidates = 64

var sessionHeaders = []string{
	"CommandCode-Session-Id", "X-Claude-Code-Session-Id", "session-id", "session_id",
	"x-session-affinity", "x-deepseek-harness-session-id", "agent-session-id", "x-session-id",
}

// Resolver prefers real conversation IDs, then completed transcript prefixes.
// It never attempts fuzzy content matching or retains request/response bodies.
type Resolver struct {
	store *Store
	cache Cache
}

func NewResolver(store *Store, cache Cache) *Resolver {
	return &Resolver{store: store, cache: cache}
}

func (s *Store) digest(parts ...string) string {
	h := hmac.New(sha256.New, s.secret)
	field(h, []byte("conversation-v2"))
	for _, p := range parts {
		field(h, []byte(p))
	}
	return digestHex(h.Sum(nil))
}

func explicitSession(headers http.Header) string {
	for _, name := range sessionHeaders {
		values := headers.Values(name)
		if len(values) != 1 {
			continue
		}
		value := strings.TrimSpace(values[0])
		if len(value) == 0 || len(value) > 256 || value == "null" || value == "undefined" {
			continue
		}
		valid := true
		for i := range len(value) {
			if value[i] < 32 || value[i] > 126 {
				valid = false
				break
			}
		}
		if valid {
			return value
		}
	}
	return ""
}

// Turn holds bounded digest state for one request; Root is safe to pass to the
// existing account-scoped session derivation. Call Complete only on success.
type Turn struct {
	Root          string
	resolver      *Resolver
	namespace     string
	prefix        []byte
	rememberInput bool
}

func (r *Resolver) Resolve(ctx context.Context, identity string, headers http.Header, messages []convert.Message) *Turn {
	namespace := r.store.digest("identity", identity)
	if id := explicitSession(headers); id != "" {
		return &Turn{Root: r.store.digest("explicit", namespace, id)}
	}
	var prefix, opening, first []byte
	var candidates []string
	hasAssistant := false
	lastRole := ""
	addCandidate := func() {
		if len(candidates) == maxCandidates {
			copy(candidates, candidates[1:])
			candidates = candidates[:maxCandidates-1]
		}
		candidates = append(candidates, r.store.digest("prefix", namespace, digestHex(prefix)))
	}
	for _, m := range messages {
		if m.Role == "system" || m.Role == "developer" {
			continue
		}
		d := digestMessage(m)
		if first == nil {
			first = d
		}
		if opening == nil && m.Role == "user" {
			opening = d
		}
		prefix = advance(prefix, d)
		lastRole = m.Role
		if m.Role == "assistant" {
			hasAssistant = true
			addCandidate()
		}
	}
	if hasAssistant && lastRole != "assistant" {
		addCandidate()
	}
	if opening == nil {
		opening = first
	}
	if opening == nil {
		for _, m := range messages {
			opening = advance(opening, digestMessage(m))
		}
	}
	fallback := r.store.digest("fallback", namespace, digestHex(opening))
	if r.cache == nil {
		return &Turn{Root: fallback}
	}
	for i, j := 0, len(candidates)-1; i < j; i, j = i+1, j-1 {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	}
	root := ""
	if len(candidates) > 0 {
		var err error
		var match Match
		match, err = r.cache.Lookup(ctx, candidates)
		root = match.Root
		if err != nil {
			return &Turn{Root: fallback}
		}
	}
	if root == "" || root == ambiguousRoot {
		root = digestHex(randomBytes(32))
	}
	return &Turn{Root: root, resolver: r, namespace: namespace, prefix: prefix, rememberInput: hasAssistant}
}

func (t *Turn) Complete(ctx context.Context, response *ResponseDigest) {
	if t == nil || t.resolver == nil || ctx.Err() != nil {
		return
	}
	r := t.resolver
	aliases := []string{r.store.digest("prefix", t.namespace, digestHex(advance(t.prefix, response.sum())))}
	if t.rememberInput {
		aliases = append(aliases, r.store.digest("prefix", t.namespace, digestHex(t.prefix)))
	}
	_ = r.cache.Remember(ctx, aliases, t.Root)
}
