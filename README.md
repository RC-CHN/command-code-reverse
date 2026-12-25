# command-code-reverse

Reverse engineering of the [Command Code](https://commandcode.ai) CLI
protocol (initial analysis: `1.32.2`; latest static review: `1.100.3`), plus a production-grade Go proxy that
exposes its upstream API as an OpenAI-compatible interface.

[中文文档](./README.zh-CN.md)

## What's inside

| Path | Description |
|---|---|
| `analysis/v1.32.2/` | Protocol analysis (Chinese): endpoints, auth, wire format, streaming events, plan enforcement, fingerprint algorithm, cache behavior — verified live |
| [`analysis/v1.51.3/`](./analysis/v1.51.3/README.md) | Changes since 1.40.1: cached system blocks, spend caps, model catalog, package provenance and local compatibility tests |
| [`analysis/v1.54.2/`](./analysis/v1.54.2/README.md) | Upstream review: unchanged core protocol, refreshed offline version and two new fallback models |
| [`analysis/v1.62.1/`](./analysis/v1.62.1/README.md) | Upstream review: Jev decision API (live verified), BYOK Responses support, eight new chat models, unchanged core chat wire |
| [`analysis/v1.79.1/`](./analysis/v1.79.1/README.md) | Static review: cache-write usage event, optional ACP/RPC header, model catalog changes; core chat and reasoning replay unchanged |
| [`analysis/v1.87.3/`](./analysis/v1.87.3/README.md) | Static review: refusal aliases, Jev 100-question limit, model additions and rich client catalog |
| [`analysis/v1.88.1/`](./analysis/v1.88.1/README.md) | Static review: CLI image/context recovery and background free-model routing; proxy catalog refreshed and upstream request-size errors mapped to 413 |
| [`analysis/v1.91.1/`](./analysis/v1.91.1/README.md) | Static review: compatible chat/CoT/Jev paths, retired internal DeepSeek header, 14 added models and CLI notices; offline version and visible model catalog refreshed |
| [`analysis/v1.100.3/`](./analysis/v1.100.3/README.md) | Static review: gateway migration to `/v1`, client-upgrade error classification gap, MOAT metadata and 22 added models; session identity and shared cache added; remaining gateway/catalog changes pending |
| `proxy/` | **commandcode-proxy** — Go service bridging `POST /alpha/generate` (NDJSON streaming) to `/v1/chat/completions` (OpenAI SSE) |
| `.github/workflows/` | CI (vet + race tests + lint + image build) and tag-triggered releases |

## Why

Command Code sells multi-model subscriptions behind a proprietary CLI.
Its `/alpha/generate` endpoint speaks NDJSON, requires a dozen disguise
headers, and returns billing/plan failures as in-band stream markers —
incompatible with the OpenAI ecosystem out of the box. This proxy makes
any OpenAI SDK work against it, with proper error semantics
(`402 insufficient credits`, `403 model not in plan`), key pooling,
and observability.

## Quick start

```bash
cp .env.example .env   # set COMMAND_CODE_API_KEY and PROXY_API_KEY
cd proxy
npm --prefix web ci         # Node.js 24
npm --prefix web run build  # embed the dashboard assets
go run ./cmd/commandcode-proxy
```

```bash
curl -N http://localhost:3050/v1/chat/completions \
  -H "Authorization: Bearer $PROXY_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"deepseek/deepseek-v4-flash","stream":true,
       "messages":[{"role":"user","content":"hi"}]}'
```

Docker / k8s / full config reference: see [`proxy/README.md`](./proxy/README.md).

Jev decisions are available at `POST /v1/systemone`, with native JSON and
independent key breakers. Choice questions allow 20 options by default;
`JEV_UNLOCK_MAX_OPTIONS=true` unlocks up to 255. See the
[Jev interface and error handling](./proxy/README.md#jev--system-one).

An optional Chinese-language live dashboard at `/dashboard/` shows per-key
routing, request/token/cost statistics and on-demand account credits. Enable
`DASHBOARD_ENABLED=true` for access without login by default; set a separate
`DASHBOARD_API_KEY` to require authentication. All statistics
stay in bounded memory and reset on restart; prompts and responses are never
stored in the dashboard. See [dashboard configuration](./proxy/README.md#实时面板).

## Design highlights

- **Conversation identity** — client session headers take priority; optional Redis sharing with bounded local LRU fallback and automatic recovery.
- **Go implementation** — standard-library HTTP handling, go-redis for Redis, miniredis for tests.
- **Fill-first key pool** with per-key circuit breakers, maximizing
  prefix-cache locality (verified: >98% cache hit on repeated prefixes).
- **Replayable device fingerprint** — deterministic HMAC derivation from a
  seed survives k8s pod reschedules; no PVC required.
- **Terminal marker mapping** — in-band billing/plan failures become
  explicit 402/403 responses instead of mysterious empty 429s.
- **Information hygiene** — internal upstream events (`start-step`,
  `provider-metadata`) are stripped; cost is surfaced via logs,
  Prometheus metrics, or an opt-in response header.
- **Graceful operations** — `/healthz`, cached-probe `/readyz`,
  `/metrics`, `/version`, SIGTERM drain for in-flight streams.

## Releasing

```bash
# update CHANGELOG.md, then:
git commit -m "chore(release): vX.Y.Z"
git tag vX.Y.Z && git push && git push origin vX.Y.Z
```

The release workflow publishes cross-platform binaries to GitHub
Releases and multi-arch images to GHCR.

## License

See [LICENSE](./LICENSE). This project is an interoperability study;
billing enforcement lives on the server side and is never bypassed.
