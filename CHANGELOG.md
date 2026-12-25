# Changelog

All notable changes to commandcode-proxy are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
versioning follows [SemVer](https://semver.org/).

## [Unreleased]

## [v0.3.9] - 2026-12-25

### Added

- React + TypeScript dashboard with Ant Design and Recharts: activity/outcome/model/key charts, request filtering and detail drawer, runtime/cache health and responsive navigation. Adds a Vite scaffold, lockfile, type/lint/unit/browser checks, and frontend builds for Docker, CI and release binaries; generated assets and test output stay ignored.
- Prometheus inference totals, seconds-based latency histogram (including local rejection, stream failure and cancellation), key eligibility/routing, cache fallback and Go memory/goroutine gauges. Adds per-Pod scrape examples and query documentation while preserving legacy metric names.
- Read-only Redis verification/fallback status and key breaker reasons; dashboard and metrics polling never triggers upstream billing queries or Redis IO.

### Changed

- Precompress and cache content-hashed dashboard assets; keep page and data responses uncached.
- Make dashboard authentication optional: when enabled, the dashboard opens
  directly if `DASHBOARD_API_KEY` is empty. Configured keys still protect its
  statistics and account-usage APIs. The UI detects the authentication mode,
  supports polling and credit queries without a key, and asks for login again
  when authentication becomes required. Inference authentication is independent.

## [v0.3.8] - 2026-12-24

### Added

- Prefer valid client conversation headers and infer missing IDs from completed
  history checkpoints. Keep callers isolated and stream response digests without
  retaining bodies. Default to a bounded local LRU with a configurable 24-hour
  idle TTL and 32768 mappings. Optional Redis shares mappings across Pods, falls
  back locally on failure, and reconnects with bounded backfill that preserves
  expiry and detects conflicts. Add environment-only configuration, Compose
  overlay and Kubernetes deployment examples.

### Fixed

- Preserve upstream `session_id_required` as HTTP 400 with its error code, or
  as an SSE error after output starts, without rotating or circuit-breaking keys.

## [v0.3.7] - 2026-11-20

### Changed

- Refresh the offline CLI version fallback to `1.91.1` and add the 12 newly
  visible models from its client catalog, including GPT-6.2, Gemini 4 Carbon
  and DeepSeek V4.1 Flash Ultrafast. Remove the hidden Beam free model from
  the fallback list. Dynamic catalogs still take priority; explicit model
  IDs and request parameters remain unchanged.

## [v0.3.6] - 2026-11-08

### Added

- Extend chat failure diagnostics with typed network errors and HTTP/2 error
  codes, received-byte and event counts, last-event and finish progress,
  pending tool calls, and upstream I/O timing. Distinguish failures before
  output, mid-stream and after finish without retaining prompts, responses,
  reasoning, credentials or arbitrary upstream error text. Preserve existing
  response, timeout, retry and circuit-breaker behavior. Cover streaming and
  non-streaming paths, including real HTTP/2 stream resets, with regression tests.

## [v0.3.5] - 2026-11-02

### Fixed

- Preserve `input: {}` when replaying parameterless tool calls in message
  history, matching the upstream CLI. Empty maps are no longer omitted during
  JSON serialization, and null arguments use the existing empty-object
  fallback. This prevents upstream missing-input validation failures surfaced
  as 502 responses on subsequent turns. Cover the serialized request and both
  streaming and non-streaming paths with regression tests.

## [v0.3.4] - 2026-10-30

### Added

- Add redacted chat failure logs with a generated `X-Request-ID`, upstream trace
  correlation, actual key slot and attempt count, response phase, normalized
  error code/status and elapsed time. Diagnostics work without dashboard
  retention; when enabled, dashboard record IDs link the two views. Remove raw
  chat error text and key prefixes from failure logs, preserving response,
  retry and circuit-breaker behavior.

### Fixed

- Report upstream HTTP 413 and the CLI's request-size error signatures as
  413 `invalid_request_error` / `upstream_request_too_large`. After SSE starts,
  send the same error code and one `[DONE]` without a successful finish. Use a
  fixed diagnostic instead of echoing the upstream error body; do not retry,
  rotate keys, or open breakers for request-size failures.

### Changed

- Reduce NDJSON allocation by decoding short events directly from the reader
  buffer, retaining raw copies only for error-marker inspection. Large image
  echoes still have no fixed line limit and do not grow the retained reader
  buffer. Preserve decoded data ownership and final events arriving with I/O
  errors; simplify SSE framing without changing its wire format.
- Refresh the offline CLI version fallback to `1.88.1` and add GPT-6.1 Terra
  and Kimi K3.1 Pro to the fallback model catalog. Remove the four entries hidden
  in the client catalog: MiniMax M3.1 Flash Free, Ornith 1.5 122B Free, MiMo V2.5
  and MiMo V2.5 Pro. Dynamic catalogs still take priority and explicit model IDs
  remain unchanged; no automatic image trimming or model substitution is added.

## [v0.3.3] - 2026-10-23

### Fixed

- Renew LLM idle timeouts on upstream response bytes, including partial NDJSON
  events and heartbeat lines. Watch only upstream I/O so slow downstream writes
  do not consume the upstream idle window; guard stale timer callbacks and stop
  timers on completion. Streaming and non-streaming defaults remain 30s and 90s.
- Distinguish local idle timeouts (504 `upstream_idle_timeout`), other network
  timeouts (504 `upstream_timeout`), and interrupted connections (502
  `upstream_connection_error`) instead of reporting all read failures as 429.
  After SSE starts, emit the same structured error and one `[DONE]`; preserve
  downstream cancellation, key availability, and failure accounting without
  replaying requests or suggesting context reduction for network failures.

## [v0.3.2] - 2026-10-23

### Fixed

- Preserve explicit output-limit finishes (`length` / `max_tokens`) as successful
  responses, including reasoning-only or empty output and absent usage. Forward
  reasoning and reported usage in streaming and non-streaming responses without
  changing the requested token budget. Aborts, missing terminal events and
  incomplete tool calls still fail validation.
- Recognize the upstream CLI's refusal aliases in both `finishReason` and
  `rawFinishReason` as `content_filter`, including refusals with no visible output.

### Changed

- Raise the Jev per-request question limit from 20 to 100 to match the CLI.
  The separate Choice option limit remains 20 by default, or 255 when unlocked.
- Refresh the offline CLI version fallback to `1.87.3` and add 11 current models
  to the fallback catalog, including MiniMax M3.1 Flash, Beam 1.0, Gemini 4 Argon
  and Muse Wonder. Remove retired free Ling entries; explicit model IDs are still
  forwarded unchanged, and the live upstream catalog continues to take priority.

## [v0.3.1] - 2026-10-23

### Fixed

- Report explicit aborts, unknown/error finish reasons and malformed identifiable
  tool/terminal events as structured protocol errors instead of successful stops.
  Keep new diagnostics generic, without exposing upstream fields or arguments.
- Reject reasoning-only or empty completions and incomplete tool calls. Track
  tool-input fragments by ID until the matching complete call is validated;
  existing text or another completed call cannot hide unfinished tool input.
  Preserve normal text/tool completions, length limits and content-filter refusals.
- Delay the final SSE finish until the upstream tail completes, so a later abort,
  error or read failure cannot follow a successful finish. Reject output after
  finish and conflicting repeated finish reasons; preserve the final reason when
  later step metadata arrives.

## [v0.3.0] - 2026-10-13

### Added

- Add an opt-in, authenticated live dashboard at `/dashboard/`, with embedded
  responsive Chinese UI, process-local LLM/Jev and per-key accounting, actual
  retry attribution, independent breaker previews, and on-demand account
  balances, billing-period usage and quota windows following the upstream CLI.
  Bound request retention, model dimensions and billing concurrency; keep
  credentials, prompts, responses and reasoning out of dashboard records.
  Configuration uses `DASHBOARD_ENABLED`, `DASHBOARD_API_KEY` and
  `DASHBOARD_RECENT_REQUESTS`; no database or persistent history is required.

### Changed

- Bound Prometheus model label cardinality to 256 ordinary model IDs plus an
  overflow group, preserving aggregate counts without growing with uptime.
- Distinguish explicit zero gateway cost from absent or invalid values in
  dashboard accounting; reject non-finite and malformed optional costs.

## [v0.2.2] - 2026-10-08

### Fixed

- Report upstream streams that end without a `finish` or explicit `abort`
  event as `upstream_truncated`: HTTP 502 before output, or an in-band error
  after SSE starts. Do not turn partial responses into successful completions
  or count them as successful requests. Preserve the CLI's explicit abort
  handling and complete terminal events without trailing newlines.
- Correct the fallback context length for Step 3.5 Flash to 262,144 tokens.

### Added

- Record cache-write tokens separately in completion logs and
  `commandcode_proxy_tokens_total{kind="cache_write"}`. Read nested usage and
  `cache-write-tokens` events, including events after `finish`; use the last
  valid event only when the total is zero. Ignore invalid optional counts,
  avoid double-counting, and preserve downstream OpenAI usage fields.

### Changed

- Refresh the offline CLI version fallback to `1.79.1` following static
  protocol analysis. Explicit pins and automatic registry refresh still apply.
- Add DeepSeek V4.1 Flash Fast, Ling 3.1 Flash, Mistral Large 4 and Glyph
  Cluster to the fallback model catalog. Dynamic upstream catalogs retain
  priority, and explicit model IDs continue to be forwarded unchanged.

## [v0.2.1] - 2026-09-24

### Fixed

- Preserve assistant `reasoning_content` and ordered `content` reasoning parts
  when replaying chat history to the Command Code gateway, including tool
  continuations and reasoning-only messages. Avoid duplicating identical
  field/part representations; follow the CLI's text-only gateway behavior.

## [v0.2.0] - 2026-09-22

### Fixed

- Report optional fingerprint telemetry once per logical CLI session across
  managed rotation and passthrough, only after chat/Jev accepts an inference
  request. Idle/rejected credentials and auxiliary API calls do not trigger it.
  Use bounded asynchronous workers and deduplication, with no periodic
  lifecycle heartbeats or interference with inference circuit breakers.
- Send non-interactive CLI lifecycle metadata with a version snapshot shared
  by the body and headers, and a distinct telemetry session per active account.
  Preserve shared device identity and use Node-compatible platform/arch names.
- Track active inference until response completion, then expire idle telemetry
  sessions with configurable, account-specific windows. Only a real request
  can renew a session; skip stale queued reports and pin metadata to the
  inference's CLI version. Conversation identities remain unchanged.
- Make the complete seed-based device profile deterministic across hosts,
  without filesystem state or host probes. Replace the shared hardware template
  with stable profile v1 choices; prefer real hardware in unseeded mode and
  fill missing hardware once at startup. Existing seeded profiles may change
  once on upgrade to v0.2.0, including their thumbmark.

### Added

- Add native `POST /v1/systemone` for Jev (`noul`, `choice`, `score`), using
  existing managed/passthrough auth and ZDR headers. Preserve native JSON,
  extensions and large integers; validate complete upstream responses.
- Limit each Jev Choice to 20 options by default. The startup switch
  `JEV_UNLOCK_MAX_OPTIONS=true` allows up to 255; local 422 errors distinguish
  locked options from exceeding the upstream maximum, without sending a request.
- Reuse fill-first key rotation for Jev with entirely independent breakers,
  cooldowns and half-open probes. Honor `Retry-After`; keep policy/validation
  failures and service/network errors from triggering inappropriate rotation.
- Add Jev timeout/response-size configuration, native error status/code/param
  handling (including 422 and 529), and cancellation/invalid-response protection.
- Add the startup `CMD_ZDR` switch (off by default). Enabling it sends
  `x-cmd-zdr: 1` on chat and auxiliary upstream API requests in both auth modes.
  Invalid boolean values fail startup instead of silently disabling ZDR.
- Surface `CMD_ZDR_NO_PROVIDERS` and `cmd_zdr_no_providers` as 403 `zdr_error`
  responses (or in-band errors after SSE starts), preserving the policy error
  without rotating keys, opening their breakers, or retrying without ZDR.

### Changed

- Refresh the offline CLI version fallback to `1.62.1`; explicit version pins
  and automatic registry refresh continue to take precedence.
- Add Qwen 3.8 Omni Flash, GLM-5.3 FlashX, paid LongCat 2.0, Grok 4.7,
  Step 5 Preview, and MiMo V2.6 Pro/Pro UltraSpeed/Flash to the fallback catalog.
  Dynamic upstream model catalogs still take priority.
- Remove the retired `meituan/LongCat-2.0:free` from the fallback catalog.
  Explicit model IDs continue to be forwarded unchanged, without silently
  converting requests for the free model into paid LongCat requests.

## [v0.1.7] - 2026-09-17

### Fixed

- Read upstream NDJSON events larger than 4 MiB, including `start-step`
  echoes of multi-image requests. Preserve complete final events before
  surfacing transport errors, including when the last line has no newline.
- Report oversized chat request bodies as HTTP 413 with the configured byte
  limit and `MAX_BODY_BYTES` guidance instead of a generic invalid-JSON 400.
- Bind pooled request outcomes to the breaker generation that admitted them.
  Late responses cannot clear a newly opened breaker, release another
  request's half-open probe, or break a recovered key. Canceled/deadline-expired
  probes release their slot without declaring recovery; canceled requests
  stop before attempting another account.
- Move model/readiness network calls outside cache locks. Concurrent cold
  loads share one bounded fetch, while callers can cancel their own wait.
  Readiness continues to require a fresh probe when its cache expires.
- Serve the last model catalog during refresh and back off for 30 seconds
  after failed/empty fetches. Passthrough credentials use separate caches,
  capped at 128 entries with idle eviction and static fallback at capacity.
- Remove an unused terminal-marker hook that guessed which pooled account
  served a stream and could select the wrong account under concurrency.

### Changed

- Refresh the offline CLI version fallback to `1.54.2` after checking the
  official npm package; core gateway request and stream handling are unchanged.
- Add DeepSeek V4.1 Flash and Ling 3.0 Flash Sante to the fallback model catalog.
  Dynamic upstream catalogs still take priority; the retired V4.1 Flash Beta
  remains excluded.
- Raise the default incoming request limit from 10 MiB to 64 MiB for base64
  image conversations. `MAX_BODY_BYTES` continues to override it at startup;
  explicit values in existing deployments remain in effect.

### Performance

- Stop retaining unused full text/reasoning in SSE relays; use builders for
  non-streaming aggregation. A local 64 KiB relay benchmark reduced allocated
  bytes per request by about 90% (SSE) and 95% (non-streaming) versus v0.1.6.
  Reproduction details and concurrency coverage are in
  `analysis/concurrency-review.md`.

## [v0.1.6] - 2026-09-09

### Changed

- Revalidated the gateway protocol against `command-code@1.51.3`; added
  a versioned static analysis, package integrity/provenance, and a reproducible
  bundle comparison script. Updated the offline CLI version fallback.
- Added Qwen 3.8 Max 0902, LongCat 2.0, Gemini 3.8 Flash, Muse Spark 1.3
  and Contributor, and GPT-6 Astra to the fallback catalog. The withdrawn
  DeepSeek V4.1 Flash Beta remains excluded.

### Added

- Explicit system/developer text-block `cache_control: {type: "ephemeral"}`
  preserves system sections on the upstream wire; ordinary prompts keep the
  string form. Optional `prompt_cache: "off"` forwards the CLI cache-policy hint;
  live DeepSeek requests can still report provider-side cache hits.
- `USAGE_EXCEEDED` organization/model spend caps return 403
  `spend_limit_error`, preserving the code and message without rotating or
  circuit-breaking accounts.

### Fixed

- Missing or empty system/developer content now sends a single-space system
  placeholder, preventing upstream default CLI prompt injection. Non-empty
  prompts and explicit cache sections are preserved.
- String and object stream errors are surfaced for both streaming and
  non-streaming requests, including after partial output, instead of becoming
  empty 429s or successful partial completions.
- Nested cache/reasoning token details are recognized alongside legacy flat
  counters; explicit nested zeros take precedence without double-counting.
- Corrected obsolete README guidance about circuit-breaking upstream 5xx.
- Live testing found `tool_choice: "none"` is rejected by the upstream wire
  schema. It now sends an explicit empty tools list and omits tool_choice;
  tool-result follow-ups without a name complete successfully.
- Project slugs and `config.workingDir` now derive from the same stable Linux
  path, replacing the inconsistent Windows-derived slug/Linux body pair.
  Per-attempt request copies preserve caller data when pooled keys change.

### Validation

- Static npm bundle comparison, `go vet`, and full race regression tests.
- Opt-in live tests with both configured accounts: ordinary/SSE requests,
  conversation continuity, tools, cache sections, managed/passthrough auth,
  and process restart identity. Redacted results are under `analysis/v1.51.3/`.
- Confirmed that omitting system can inject the upstream CLI prompt (~7.6k
  input tokens in this sample), and that an unseeded process restart changes
  identity; a fixed test seed preserves it. Neither behavior was hidden by
  changing the user's .env.

## [v0.1.5] - 2026-09-02

### Fixed

- Upstream 5xx and transport failures no longer circuit-break an otherwise
  valid API key or spill the same service-wide outage across every account in
  the pool. Breakers are now reserved for key-specific failures (rate limits,
  exhausted credits, and rejected credentials), with a single half-open probe
  after cooldown to prevent a retry stampede.
- Error responses now preserve an upstream HTTP 5xx status. Transport failures
  remain 502, while a locally unavailable key pool is reported as 503 with a
  `keypool_unavailable` code and an accurate `Retry-After` value.

### Changed

- Refreshed compatibility data against `command-code@1.40.1`: the offline
  CLI-version fallback and static model catalog now include the current
  DeepSeek, Kimi, GLM, Qwen, and Tencent additions with context lengths.
  Retired Ox Alpha and MiniMax free aliases remain excluded.

## [v0.1.4] - 2026-08-27

### Changed

- Session identity is now derived from the conversation instead of wall-clock
  rotation. The upstream can reconstruct conversations by prefix-matching
  message histories, so timer-based rotation produced impossible sequences
  (IDs changing mid-conversation, interleaved conversations sharing one
  eternal per-key session). The conversation root — leading system context
  plus the first non-system message — feeds a stateless HMAC derivation:
  threadId is conversation-scoped (survives key spills), sessionId/slug are
  account-scoped (key+root). Stable from the very first request, fresh
  across conversations, zero stored state.
- Retry attempts inside one request now share a single W3C trace ID with a
  fresh span ID per attempt, mirroring the CLI's per-iteration trace spans.
  Previously every attempt rolled a fully random traceparent — a sequence
  no real CLI can emit.

## [v0.1.3] - 2026-08-26

### Fixed

- Tool-result messages without a `name` field (optional in OpenAI, sent by
  minimal clients like ReuleauxCoder) no longer fail the whole conversation
  with a misleading "expected one of user|assistant" 502. The upstream wire
  schema requires a non-empty `toolName` on every tool-result part, so the
  name is now resolved the way the CLI does: explicit name → lookup in the
  toolCallID→toolName map built from preceding assistant tool_calls →
  "unknown". Verified by replaying a real 97-message agent session against
  the live upstream: 502 before, 200 after.
- A 403 "Model/provider not recognized" (bare model names get the default
  `anthropic:` provider prefix upstream) no longer circuit-breaks a healthy
  key for an hour. Unknown model IDs are a request-shape problem: no pooled
  key will serve them, so the failure neither circuits nor rotates, and
  downstream clients get a truthful 404 `invalid_request_error`.

## [v0.1.2] - 2026-08-25

### Fixed

- A 403 `MODEL_NOT_IN_PLAN` response (model above the account's tier) no
  longer circuit-breaks an otherwise healthy key for an hour. The key stays
  in rotation — plan mismatch is per-model, not per-key — and downstream
  clients now get a truthful `403 plan_error` instead of a misleading
  "Upstream rejected the CC API key".
- Remote image URLs (`image_url` with an `https://` URL) are rejected with a
  clear 400 error instead of being silently dropped upstream, where the
  model would answer "I can't see the image".

### Added

- `GET /v1/models/{id}` retrieve endpoint (OpenAI shape, wildcard route for
  slash-bearing model IDs, OpenAI-shaped 404 for unknown models).
- `GET /v1/models` entries now carry the upstream display `name` and
  `context_length` as additive fields on the OpenAI model object.

### Verified

- Multimodal input end-to-end: `image_url` data URLs convert to the upstream
  wire format and vision models (e.g. `deepseek/deepseek-v4-flash-vision-exp`)
  actually receive the image. Non-vision models silently ignore images —
  clients must pick a vision-capable model.

## [v0.1.1] - 2026-08-25

### Fixed

- Truncated upstream streams (EOF without a finish event) now always deliver
  a terminal SSE chunk with finish_reason and usage — clients no longer hang
  waiting for one.
- `recordFailure` is wired into every failure path (upstream error, terminal
  marker, empty response, timeout); it was dead code in v0.1.0.

### Changed

- Removed dead code: write-only `lastEvent`, unused `Tracker.hc` client,
  never-set error `code` field, and parsed-but-never-consumed wire fields
  (`parallel_tool_calls`, `marketCost`, `totalTokens` — verified live to
  always equal input+output).
- Deduplicated: shared `streamState.absorb` for stream bookkeeping,
  `Client.setAuthHeaders` for the repeated auth header block,
  `toolCallArgs` for argument normalization, and `strconv.Itoa` in place of
  a hand-rolled helper.
- `usage.completion_tokens_details.reasoning_tokens` is now mapped from the
  upstream `reasoningTokens` (OpenAI-standard field).

## [v0.1.0] - 2026-08-25

Initial release.

### Added

- **OpenAI-compatible surface**: `POST /v1/chat/completions` (SSE streaming +
  aggregated non-streaming), `GET /v1/models`, `GET /v1/credits`.
- **Wire-accurate upstream client** for Command Code `/alpha/generate`
  (reverse-engineered from command-code@1.32.2): exact CLI header set,
  NDJSON event translation, tool calls/results, images, reasoning content,
  prefix-cache token passthrough.
- **Fill-first key pool** with per-key circuit breakers (insufficient credits
  1h, rate limit 1m, exponential backoff for 5xx) to maximize cache locality.
- **Error semantics**: in-band terminal markers (premium_credits_exhausted /
  model_not_in_plan / insufficient credits) map to explicit 402/403 responses;
  internal events (start-step, provider-metadata) never leak downstream.
- **Per-key sessions** with 12h+1h jitter rotation and fake project slugs.
- **Replayable fingerprint reporting**: deterministic HMAC derivation from a
  seed (k8s-reschedule-safe), persisted state file, or live collection.
- **CLI version tracking**: npm registry refresh every 24h, pin override.
- **Observability**: Prometheus `/metrics` (requests, tokens, latency, cost in
  micro-dollars), structured slog logging, `/healthz` + cached-probe `/readyz`.
- **Deployment**: multi-stage distroless image (nonroot), docker-compose,
  graceful SIGTERM drain, GitHub Actions CI (vet + race tests + lint +
  multi-arch build) and tag-triggered releases (binaries + GHCR images).
- **Version stamping**: `--version` flag, `Server` response header,
  `GET /version` endpoint; ldflags injection via CI/Dockerfile.

### Notes

- Zero third-party Go dependencies (standard library only).
- Anthropic protocol is intentionally not supported.
- Billing enforcement lives upstream; the proxy never bypasses quotas.
