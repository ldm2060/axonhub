# Fork-only feature inventory — merge of `remote/unstable` @ `19146b488` (22 upstream commits, 2026-12-26)

## This merge (2026-12-26): upstream highlights

HTTP/2 ping health checks and Retry-After overflow handling, OpenAI video content
GET/HEAD routes, OpenCode Console channels, Responses terminal `web_search_call`
preservation, explicit provider matching for model prices, atomic TypeFs writes,
detached chunked-body transactions, structured stream-error classification, form
proxy support for model fetch, quota reset handling, opt-in request body size
column, Amazon Ergo catalog data, reduced Responses WebSocket history uploads,
`channel.oauth_refresh_rejected`, strict per-model-priority round-robin,
`response.interrupt`, calendar-date timezone fixes, and dependency updates.

## This merge (2026-12-26): Hazard 0 result

- No known fork anchor has zero hits in the current working tree, and no tracked
  files were deleted by the merge. Core counts include `OwnerRule` 31,
  `CanRouteThroughChannel` 15, `RouteGuard` 38, `shared_with` 37,
  `enableSameChannelRetry` 10, `clientRestriction` 24, `concurrencyLimit` 11,
  `myUsageStatsByUser` 7, and `myDailyUsageStatsByUser` 5.
- Generated Ent/GraphQL files are still conflicted. They must be regenerated from
  the merged authored schema, not resolved by taking either generated side.
- Direct conflict watchlist: channel type enum union; per-user concurrency plus
  round-robin cursor; ZCode plus OpenCode Anthropic platforms; GitHub Copilot's
  Anthropic default endpoint; quota-binding `Operator` plus request-body-size
  resolver; channel dialog pooling/quota imports; WebSocket keepalive/admission;
  admin request scope plus body-size column; generated GraphQL/Ent bootstrap.
- Recent quota-binding fixes, max-input-token routing, and API-key deletion
  history retention are present and otherwise untouched. Re-check their anchors
  after regeneration.

## This merge (2026-12-26): decisions log

- **Hazard 2:** upstream added no SQL migration, no `DataMigrator`, and no
  `internal/build/VERSION` change. The only migration-area change is the generated
  channel enum expansion. Keep `VERSION` at `v0.2.52`; the next release is
  `v0.2.53` from the latest actual `v0.2.x` tag.
- **Authored schema:** keep the auto-merged `internal/ent/schema/channel.go` and
  `internal/server/gql/axonhub.graphql` supersets. They retain every fork field,
  edge, policy, and GraphQL surface while adding OpenCode Console and request
  body sizes. Startup uses `WithDropColumn(true)`, so replacing the authored
  schema with upstream would be destructive.
- **Generated code:** bootstrap the conflicted generated files only enough to run
  generation, then regenerate Ent and gqlgen with `github.com/ldm2060/axonhub`
  mappings. `Channel.Requests` must keep `totalCount[1]` while gaining upstream's
  `requestBodySizesSelected` handling.
- **Runtime hybrids:** preserve fork ZCode, GitHub Copilot Anthropic, per-user
  concurrency, WebSocket keepalive/admission, quota-binding resolver, channel
  pooling/quota UI, and admin request scoping while adopting upstream OpenCode,
  strict round-robin, request body size, video content, and retention changes.
- **Frontend:** keep `@types/hast`, adopt the sort-imports major bump, regenerate
  the lockfile, take upstream catalog data, and union the channel/request UI
  conflicts. The new proxy helper must import `ProxyType` from `../data/schema`.
- **Fork adaptations:** rewrite all upstream `looplj` project paths before tidy or
  generation; keep the Docker Vite `--outDir /build/dist` override; keep resolver
  helpers out of `*.resolvers.go`; preserve owner-first Ent policies and fork i18n.
- **WebSocket retention:** the conflicted suffix/history hunk takes upstream's
  fingerprint-based `webSocketTurn`/`webSocketInput` implementation; the fork's
  keepalive probe, in-flight guard, and admission code elsewhere in the merged
  files remain intact.
- **OAuth auto-refresh:** upstream's `ChannelService.setupAutoRefresh` method is
  the shared implementation; the fork ZCode and Kimi call sites now call it through
  `svc.setupAutoRefresh` so refresh-rejection events are published.
- **Frontend integration:** react-day-picker 10 uses `autoFocus` (not
  `initialFocus`), while `parseCalendarDate` keeps the upstream timezone fix. The
  usage-monitor Zod schema and `normalizeChannel` both preserve the `channelID`
  field already selected by its GraphQL queries, preserving the quota-attribution
  guard.
- **Verification so far:** all 54 fork anchors resolve after regeneration; no
  conflict markers, tracked deletions, or upstream module-path leaks remain.
  Frontend format, lint, typecheck, 683 unit tests passed (2 skipped), production
  build, and bundle budgets pass. Root, `llm`, and desktop Go builds and full test
  suites pass; root and `llm` golangci-lint gates report `0 issues`.
- **Test-fixture integration:** the upstream chunked-request tests now pass the
  new `reasoningEffort` argument to `CreateRequestExecution`; the plugin Fx
  harness provides the fork's `UsageMonitorService` dependency.
- **Local upgrade/browser check:** the merged `v0.2.52` binary booted against the
  copied `v0.2.51` database, `/health` returned 200, SQLite integrity is `ok`, and
  `system_version` advanced to `v0.2.52`. Dashboard, channels (including OpenCode
  Console), requests (including the request-body-size column), usage monitors,
  and model date fields loaded without new console errors. The verification
  server was stopped afterward.

## Post-merge regression fix (2026-12-27): monitor period estimates

- Root cause: `usageMonitorChannelsList` selected `channelID`, but
  `normalizeChannel` did not copy it into the Zod input. Because the schema field
  was optional, every monitor normalized to `channelID: undefined`; the header
  quota popover then stripped `periodCost` / `periodQuota` as if no attribution
  channel were bound.
- Fix: preserve `raw.channelID` in `normalizeChannel` and make the schema field
  nullable but required, so a future omission fails loudly. Never replace it with
  the binding `channel.id` or `providerType`.
- Coverage: behavior tests execute the production normalization and rendering
  path. A bound monitor must render its estimated period quota; an unbound
  monitor with a binding channel and stale estimates must render none.
- Fresh-cache `llm` lint also found six merge-introduced issues: canonical WebSocket
  header casing, one gofumpt blank line, an integer-range loop, and a backward
  slice loop modernized with `slices.Backward`.
- Browser verification used an isolated database containing a bound monitor with
  stored estimates. The header provider-quota popover rendered “预计周期额度” and
  “已用 US$1.50 / 约 US$6.00”; an unbound Copilot monitor still rendered no period
  estimate. No console errors were reported, and the verification server was
  stopped afterward.
- Anchors that must survive future merges: `channelID: raw.channelID ?? null`,
  `if (monitor.channelID) return limits`, `delete next.periodCost`,
  `delete next.periodQuota`, and the bound/unbound period-estimate tests in
  `frontend/src/components/quota-badges.test.mjs`.
- Release context: `v0.2.53` was published from `c6f4cd000` before this regression
  fix; the fix commits are post-release and are not included in that tag.

# Fork-only feature inventory — merge of `remote/unstable` @ `6fa3978f9` (30 upstream commits, 2026-12-19)

## This merge (2026-12-19): upstream highlights

Gemini Interactions API (#2839), discarding embedded Base64 media from saved requests
(#3237), opt-in Zstd compression of unique request body chunks (#3235), API-key self-service
usage with time ranges and usage charts (#3210/#3229), Codex credit balance in provider
quotas (#3239), channel limiter release deferred until request completion (#3223),
password-manager-safe channel form fields (#3217), Responses reasoning deltas without waiting
for signatures (#3225), dot-star override paths for array deletes (#3238), day-card cost
grouping (#3218), startup error printing (#3236), and dependency bumps (Go 1.27.5).

## This merge (2026-12-19): decisions log

- **Hazard 2:** upstream added no SQL migration and no version-gated `DataMigrator`. The only
  schema change is the generated Atlas schema adding `request_body_chunks.encoding`
  (int16, default 0 = raw bytes, so existing rows stay valid), applied at boot. No rename;
  `internal/build/VERSION` stays `v0.2.49` until the release bump (next: `v0.2.50`).
  Upstream's ancient `datamigrate/v0.3.0.go` and `v0.4.0.go` were already in the merge base —
  a long-standing track difference, not a gap from this merge.
- **Modules:** all four `go.mod` files rebuilt from upstream's baseline with the fork module
  paths, the renamed afero modules plus their `replace` mirrors, and `go mod tidy` restoring
  the fork's direct requires (`gorilla/websocket`, `oliveagle/jsonpath`, `x/sys`). 29
  upstream-new Go files carried the `looplj` path; tidy on an unmapped tree "resolves" them by
  adding the upstream module as a dependency — rewrite paths **before** the first tidy.
  `frontend/pnpm-lock.yaml` was reconciled from the fork's lockfile (keeps
  `@lobehub/icons@5.23.1`, `@types/hast`); `package.json` keeps the fork's build/lint/typecheck/
  bundle scripts.
- **RequestExecution policy (Hazard 1/4):** the auto-merge left two `Policy()` methods — the
  fork's owner-first rule set (`fff33b9ae`) and upstream's `return Request{}.Policy()`
  (`6d0373d7e`). Kept upstream's delegation: the fork's `Request` policy already leads with
  `OwnerRule()` and uses the project-scoped API-key rule, so the fork's broader duplicate
  (`APIKeyScopeQueryRule`) was deleted. This is the one anchor-count change
  (`OwnerRule` 32 → 31 files).
- **conf.go:** fork's `Avatar` and `QuotaChannelBinding` kept alongside upstream's
  `RequestBodyZstd`.
- **chat.go:** upstream's `result.ReleaseChannelAdmission` argument layered onto the fork's
  `handlers.systemService()` helper and nil guard.
- **request.go:** both sides additive — the fork's reasoning-effort helpers
  (`requestReasoningEffort`, `executionReasoningEffort`, `reasoningEffortFromJSON`) kept beside
  upstream's `requestBodyForStorage`.
- **inbound_stream.go:** taken from upstream whole; the fork's only deltas were the module path
  and one blank line.
- **gqlgen two-pass bootstrap:** HEAD's `system.resolvers.go` loads against ours'
  `generated.go`; pass 1 rewrote the existing resolver's signature before its validation
  failed on the stale body, pass 2 with the merged resolver validated. `UpdateStoragePolicyInput`
  now maps to `biz.UpdateStoragePolicyInput`; `StoragePolicy` gains the `requestBodyZstd`
  resolver; the fork's runtime-monitor resolvers are untouched.
- **quota-badges.tsx:** the fork's extraction of `PeriodQuotaEstimate` into
  `quota-window-display` kept; upstream's new `CodexCreditBalance` added.
- **channels-action-dialog.tsx:** the fork's `!isKimiCodeType` base-URL block kept with
  upstream's #3217 attributes (`type='url'`, `data-bwignore`, `data-1p-ignore`,
  `data-lpignore`, `noValidate`).
- **storage-policy-settings.tsx:** upstream's rework taken whole — the fork's deltas were
  formatting, line endings and an unused helper that upstream now uses.
- **Traces:** upstream's discarded-media guards; `providers.json` from upstream (the fork's
  deltas were prettier only).
- **Locales:** three-way key-level merge (`.agent/tmp/merge_locale.py` pattern: upstream order,
  fork-only keys appended, fork value wins on a real conflict). `apikeys.json` keeps the fork's
  delete-dialog copy ("history is kept") beside upstream's `apiKeyUsage.*`.
- **request-conversation.ts:** upstream's new `gemini/interactions` branch now always assigns
  `tools`; the fork keeps the unassigned declaration that its lint config requires.
- **interactions.go:** uses the fork's `StreamWriter` contract (`WriteSSEStreamWithOptions`).
  Upstream-new tests pass `nil` PoolingGate and the fork's reasoning-effort argument.
- **Upstream-new `llm` files under the fork's stricter lint config:** `golangci-lint fmt`
  first (gofumpt wants blank lines between declarations and grouped `var` blocks), then eight
  findings hand-fixed in `llm/transformer/interactions` — `//nolint:maintidx` on `toWire` and
  `TransformRequest` (the `aisdk` precedent), `errors.AsType`, range-over-int, `maps.Copy`.
  Never `go fix`, which rewrites the whole repo.
- **Fork adaptations confirmed unchanged:** nav removals, privileged-only project tab,
  `/admin/runtime` item, `system-tabs.ts` lazy boundary, Dockerfile `--outDir /build/dist`,
  plugin parity (`1.0.0-beta10` is already ahead of upstream's `v1.0.0-beta9`), workflow diffs
  limited to the Go 1.27.5 bump.

## Post-resolution verification (2026-12-19)

- Fork anchors rechecked: every anchor in the table below resolves in the merged tree, plus the
  newer `maxConcurrentPerUser`, `channelUserConcurrencyKey`, `SkipSoftDelete`, and
  `transformerMetadataKeyOutputConfigEffort`.
- Go: all four modules build and vet; `golangci-lint` passes in all four (the root run needs
  more than the 10-minute timeout on this machine — `0 issues` plus `Timeout exceeded` is not a
  pass); root and `llm` test suites pass (52 packages each), as do the desktop module's tests. `TestWebSocketExecutorKeepaliveProbeEvictsDeadPooledConn` failed
  once while three heavy jobs ran concurrently and passed in isolation and on a full re-run —
  load-only, the keepalive executor is untouched by this merge.
- Frontend: lint, `format:check`, `typecheck`, 641 unit tests (2 skipped), build, and bundle
  budgets pass.
- Upgrade path: the previous binary booted on a copy of the real database (`v0.2.48`); the
  merged binary added `encoding` and moved `system_version` to `v0.2.49` with no errors, then
  upgraded the live database in place.
- Browser (live instance, 8090): dashboard, channels list, channel edit dialog (#3217 attributes
  and the fork's "单渠道重试" switch), rate-limit dialog ("单用户最大并发数"), grouped models,
  request detail with a rendered cURL command, usage monitor, storage policy (new Zstd /
  Base64 switches and unsaved-changes draft state, nothing saved), 系统监控, API keys, and the
  new public `/api-key-usage` page — no failed requests, no error boundaries.

## Post-merge fork feature (2026-12-19): channel-level max input tokens

- Adds `MaxInputTokens` / `maxInputTokens` to channel settings, the symmetric counterpart of the
  fork-only `MinInputTokens` (`86b2db24b`). Upstream has neither setting.
- `candidates_min_tokens.go` was renamed to `candidates_input_tokens.go` and its selector to
  `InputTokensSelector` / `WithInputTokensSelector` / `withinInputTokenBounds`; the call site is
  the line after `WithAvailabilitySelector` in `select_candidates.go`. Both bounds are inclusive;
  `MaxInputTokens` of `nil` or below 1 means no maximum. A request outside the bounds is dropped
  from that channel before load balancing and fails with the invalid-model error when no channel
  is left. The token count is `estimatePromptTokens`, a character estimate.
- The frontend field lives in the rate-limit dialog's "路由策略" card. It refuses a maximum below
  the minimum (`maxInputTokensBelowMin`) and a value below 1 (`maxInputTokensPositive`); the
  server-side "below 1 means unset" rule only exists for API clients.
- Anchors that must survive future merges: `MaxInputTokens`, `maxInputTokens`,
  `WithInputTokensSelector`, `withinInputTokenBounds`,
  `channels.dialogs.rateLimit.fields.maxInputTokens.*`,
  `channels.dialogs.rateLimit.errors.maxInputTokensBelowMin`, and
  `channels.dialogs.rateLimit.errors.maxInputTokensPositive`.

# Fork-only feature inventory — merge of `remote/unstable` @ `f6c67f67` (23 upstream commits, 2026-12-12)

## This merge (2026-12-12): upstream highlights

Unknown-currency model-price exchange rate handling (#3196/#3184), tier-bound validation (#3189),
Gemini quoted-integer tool schemas (#3175), Gemini thinking capability fitting (#3159), Gemini
Base URL version override (#3182), `xjson` transforms inside `additionalProperties` (#3190),
Ollama `think=false` (#3188), OpenAI stream chunks without choices/usage (#3153), prompt cache
key clamping (#3160), Mistral Studio/Vibe support (#3162), request retried-channel filtering
(#3152), scheduled-disable re-enable rules (#3143), profile security/OIDC translations
(#3179), tag popover sizing (#3156), day-card weekly/monthly periods (#3161), and dependency /
model-developer data updates.

## This merge (2026-12-12): decisions log

- Resolution is complete. The previous merge's anchor table below remains the mandatory
  post-resolution checklist.
- No upstream data-migration files or `internal/build/VERSION` changes are present in
  `HEAD...MERGE_HEAD`; Hazard 2 requires no migration rename. The next release remains the
  latest fork tag plus one patch (`v0.2.47` → `v0.2.48`).
- Codex compatibility fix: register the complete Codex surface under both `/codex` and
  `/v1/codex`, because current Codex clients append `/models` / `/responses` to a configured
  `/v1/codex` base URL. The reported `/v1/codex/models` 404 came from the static API 404 handler,
  not from the compatibility switch. Documentation and the compatibility settings copy now
  name both bases.
- Live baseline on the previous `v0.2.46` binary and a copy of the existing DB: with Codex
  compatibility enabled and a local catalog fixture, `GET /codex/models` returned 200 while
  `GET /v1/codex/models` returned the exact reported `path not found` JSON 404.
- Ent/GraphQL: regenerated from the merged schema superset. All 39 Ent tables and the fork's
  channel ownership, visibility, sharing, quota-binding, pooling, client-restriction and
  usage-monitor fields survive; both fork and upstream transform options are exposed.
- Backend hybrids: kept the fork's ZCode/Kimi/Copilot routing and moved Kimi/ZCode dispatch
  into the shared model-fetch entry point so auto-sync cannot bypass it; combined image
  pruning with `DowngradeMidConversationSystem` and made raw-body pass-through skip whenever
  either transform is active; preserved fork inbound-header behavior alongside upstream's
  response-header callback; kept upstream Gemini thinking resolution and Mistral support.
- Verification exposed a Windows-only concurrent settings-patch failure once the Go test
  cache was invalidated. Settings patches now use striped per-channel in-process locks plus
  bounded, context-aware CAS backoff, so same-process patches cannot overwrite each other
  while cross-process version conflicts still retry safely.
- Frontend hybrids: kept fork quota pools/monitor bindings and added upstream Mistral quota
  rendering; preserved fork channel cells, request scoping and transform controls while
  adding upstream price, retry-filter, realtime and Mistral channel support.

## Post-merge fork feature (2026-12-12): channel-level per-user concurrency

- Added `MaxConcurrentPerUser` / `maxConcurrentPerUser` to channel rate-limit settings,
  GraphQL input/output, the frontend form/schema/query, and English/Chinese locales.
- Admission is process-local per `(channel ID, user key)`: acting user first, API-key owner
  fallback, and independent budgets for ownerless service-account keys. Excess requests
  return HTTP 429 without queueing, channel-health penalty, provider cooldown, or
  same-channel retry; failover to another channel remains allowed.
- Anchors that must survive future merges: `MaxConcurrentPerUser`, `maxConcurrentPerUser`,
  `channelUserConcurrencyKey`, `TryAcquireUser`, `ReleaseUser`, `UserInFlight`,
  `channel_user_concurrency_exceeded`, and
  `channels.dialogs.rateLimit.fields.maxConcurrentPerUser.*`.
- Verification: root/`llm` builds, lint, and tests pass, as does `make test-backend-all`;
  the frontend gate and browser save/read-back check pass. Race tests could not run because
  this Windows environment has no `gcc`.

## Post-resolution verification (2026-12-12)

- Fork anchors rechecked after the final edits: `OwnerRule` 28, `CanRouteThroughChannel` 15,
  `RouteGuard` 38, `enableSameChannelRetry` 10, `shared_with` 37, `myUsageStatsByUser` 7,
  `myDailyUsageStatsByUser` 5, `manage_own_channels` 14, `usePresenceExitGuard` 4,
  `auth.signIn.links.signUp` 6, `clientRestriction` 24, `concurrencyLimit` 11, and
  `coding-plan` 17. Fork-only Ent tables and all three merged transform options remain in
  generated code. No `github.com/looplj/axonhub` leaks, conflict markers, unresolved index
  entries, whitespace errors, or unformatted changed Go files remain; the Docker Vite
  `outDir` override is intact.
- Root and `llm` builds pass with `GOEXPERIMENT=jsonv2`. Root and `llm` tests pass, as does
  `make test-backend-all` (root, `llm`, desktop). Root and `llm` `golangci-lint` pass, including
  a cache-clean root run, a warmed full root run, and `--new-from-rev=HEAD`. Focused Codex
  route, transform-option, and concurrent channel-settings regression tests pass.
- Frontend lint, `format:check`, `typecheck`, 607 unit tests (605 passed, 2 skipped), build,
  and bundle budget checks pass.
- The previous `v0.2.46` binary booted on `.agent/summary/merge-upstream-upgrade.db`, and the
  merged binary upgraded that same copy with no migration errors. Live Codex checks on the
  merged build returned identical 200 catalogs from `/codex/models` and `/v1/codex/models`,
  returned the compatibility JSON 404 when disabled, and kept strict authentication at 401.
- Browser verification passed for dashboard, channels list/edit/transform options (including
  `maxImages` and `imagePruneBatchSize`), grouped models, request filters including retry
  status, usage monitor, plugins, profile security, system security, and Codex compatibility
  settings. A clean authenticated tab had no console errors; the OIDC identity section was
  absent because the local DB has no OIDC providers configured. Verification servers and
  browser tabs were stopped/closed afterward.

# Previous merge inventory — `remote/unstable` @ `ee7206323` (18 upstream commits, 2026-12-05)

Generated per merge-upstream skill **Hazard 0**. Every anchor below must still resolve in the
merged tree after conflict resolution. Verify with `git grep -l <anchor>` — an anchor with zero
hits is a silently dropped fork feature.

## This merge (2026-12-05): upstream highlights

Responses web-search output indexes (#3149), initialization redirect (#3148), request error
message truncation (#3147), Antigravity OAuth credential reuse (#3146), SSRF media/download and
Redis cache scoping (#3139), request-live 0.4.0 (#3133), failed-request channel cache clearing
(#3134), Jina Voyage rerank compatibility (#3131), Codex goal normalization (#3119), service
account scope listing (#3130), Ollama response/token mapping (#3126/#3112), OpenCode Go Decisions
endpoints (#3124), realtime endpoint/configuration improvements (#3114), model developer data
sync (#3115), and Go/frontend dependency updates.

## This merge (2026-12-05): decisions log

- **Hazard 2:** upstream added no Ent schema or migration changes. No data migration was added,
  renamed, or registered; `internal/build/VERSION` stays `v0.2.46` (latest `v0.2.x` tag + 0 until
  the post-merge release bump).
- **Dependencies/module path:** took upstream's Go/frontend dependency baseline, restored the
  fork module paths, local `llm` replacement, `ldm2060` afero module names/replacements,
  `oliveagle/jsonpath`, direct `x/sys`, frontend build/quality scripts, `@types/hast`, and the
  fork's newer `@lobehub/icons` line. Regenerated `frontend/pnpm-lock.yaml`; all exact
  `github.com/looplj/axonhub` leaks in Go/mod/workflow files were rewritten to `ldm2060`.
- **Realtime frontend hybrid:** kept upstream's stricter `parseRealtimeBaseURL` validation,
  provider version-prefix handling, IDN normalization, model-fetch host derivation, and shared
  badge color. Kept the fork's empty Qwen host input + translated placeholder, custom host
  carryover when switching to OpenAI, `!isKimiCodeType` base-url guard, and ZCode OAuth field.
- **Channel cache invalidation:** kept the fork's optimistic status update and quota-monitor
  binding invalidations, and added upstream's `allChannelSummarys` invalidation for status,
  delete, and bulk-delete mutations.
- **Backend test/import conflicts:** kept both fork auto-trim model tests and upstream Antigravity
  OAuth reload coverage; merged ZCode/Kimi/realtime imports with upstream's new imports using the
  fork module path.

## Post-resolution verification (2026-12-05)

- Fork anchors rechecked after conflict resolution: `OwnerRule` 32, `CanRouteThroughChannel` 15,
  `RouteGuard` 38, `enableSameChannelRetry` 10, `shared_with` 37, `myUsageStatsByUser` 7,
  `myDailyUsageStatsByUser` 5, `manage_own_channels` 14, `IsAdmin` 23, `CanGrantAdmin` 3,
  `clientRestriction` 24, `concurrencyLimit` 11, `coding-plan` 17; fork-only quota, pooling,
  API-key profile, ZCode/Kimi, usage-monitor, and i18n files/keys all remain present.
- Full root and `llm` Go test suites pass; root and `llm` builds pass. Root and `llm`
  `golangci-lint run --timeout 10m --max-same-issues 50 ./...` pass. Frontend lint,
  `format:check`, `typecheck`, unit tests, build, and bundle budget checks pass.
- Final binary booted on the existing profiling DB with no unexpected migrations. Browser
  verification passed for dashboard, channel list/edit dialog, API-key service-account scope
  picker, grouped models table, usage-monitor page, and plugins page with no console errors.
- Restored upstream's fragment-aware GraphQL transaction wrapper and plugin task GraphQL
  executor wiring, which the auto-merge had silently dropped. Added standalone plugin grant
  handling to the fork's channel/model visibility and manage-own rules so plugin tasks keep
  their explicit grant ceiling without inheriting the invoking user's identity.
- Replaced the generated `Systems`/`System.ID` panic stubs with owner-only resolvers. Raw JWT
  secret rows remain filtered by the existing `SystemJWTSecretKey` privacy constraint, and
  `System` is intentionally excluded from the generic `node`/`nodes` resolver map.
- Fixed two real user-service regressions found by the full suite: system flows no longer run
  user scope-grant checks before discovering there is no user, and revoking ownership no longer
  requires the caller to be able to grant ownership.
- Adapted stale tests to preserved fork contracts: personal API keys may be rotated by the
  creator, system owner, or `write_api_keys` holder; published models remain readable by a
  write-only editor; manual catalog subsets keep both selected channel associations. The
  Windows-only lumberjack temp-file cleanup test is skipped on Windows.

## This merge (2026-11-28): upstream highlights

Plugin system: community plugin hosting (#3088) + registry read from axonhub-plugins, managed
tables + page access (#3086), scheduled tasks + dynamic SQL (#3080), task GraphQL + nav badges
(#3095), gateway server middleware (#3069), read-only model catalog checks (#3110), jev-guard
maxTurns (#3103) and fail-blocked default (#3104). Realtime: OpenAI + Bailian/Qwen WebSocket
gateway (#3051) with coder/websocket transport (#3091), WebSocket lanes (#3094/#3096/#3098),
prefer configured Responses WebSocket (#3079), structural migration `biz.MigrateChannelRealtime`.
Channels: 统一渠道限流状态 (#3101), Vertex mixed API key + service account credentials (#2855),
Claude Code OAuth model fetch (#3061), default exchange rate for model prices (#3060), bulk
import global models + reference price sync (#3067). Also: Codex compatibility config blocks
split (#3081), watermark prompt_extend (#3082), moonshot K2.6/K2.7 Code/K3 sampling omission
(#3097), ollama seed/penalties (#3083) + tool_calls finish_reason (#3064), Gemini final
thought-signature chunk (#2721), Codex Guardian review linking (#3078), Go 1.27.4 bumps.

## This merge (2026-11-28): decisions log

- **Module path**: 91 upstream files rewritten `looplj`→`ldm2060`; `go.mod`/`llm/go.mod` taken from upstream with the fork's `afero-s3`/`afero-webdav` replaces restored.
- **Hazard 2**: upstream added NO version-gated DataMigrator. `datamigrate/migrator.go` gained an unconditional structural call `biz.MigrateChannelRealtime` (idempotent, runs even when the stored version is current) + new `plugin_schedules`/`plugin_schedule_runs` tables via ent schema. No version rename needed (upstream VERSION still `v1.0.0-beta9`; ours stays `v0.2.43` until the release bump).
- **System entity GraphQL exposure (Hazard 1)**: upstream's `entgql.Skip(SkipAll)` on `internal/ent/schema/system.go` was reverted to the fork's `QueryField+RelayConnection+Mutations` — ours' generated gql trio depends on the `systems()` query, and restoring it keeps ent graph consistent. Nothing in the fork UI uses `systems()` today, but regenerating without it invalidated ours' generated.go.
- **APIKey.key where-input (Hazard 1)**: upstream added `SkipWhereInput` to the API key field; the fork's API-keys page searches by key (`keyContainsFold` OR-search) so the skip was dropped to keep the fork feature.
- **`conf/conf.go`**: kept the fork's 120s `llm_stream_idle_timeout` default (upstream's 600s), took upstream's new `server.realtime.*` defaults.
- **Responses WebSocket (Hazard 3 hybrid)**: kept the fork's admission skeleton in `processMessage` (copy-commit `nextSession` + `AcquireWebSocketConcurrency` gate + reservation undo) and adopted upstream's budget accounting (transient `session.mergedBytes`, refund-at-exit defer, `WithResponsesWarmupAccepted`, conditional lease retirement) and coder/websocket `CloseNow` lifecycle. Fork's `startKeepaliveProbe` kept, translated gorilla→coder (`conn.Ping`); fork's gorilla `dial` dropped (upstream's 3-return dial lives in the new `websocket_dial.go`). `pooledWebSocketConn` carries BOTH upstream's `receiver/activityConn` and the fork's `done` channel (probe stop) — the close path calls `receiver.close()` then `close(done)`.
- **llm tests**: gorilla-based fork tests (`websocket_executor_test.go`, lane test) translated to coder/websocket API; fork's `Upgrader`/`WriteJSON`/`WriteControl` gone.
- **gqlgen bootstrap (two passes)**: the gql package cannot load until generated files match BOTH sides' resolvers. Pass 1: moved `plugin.resolvers.go plugin_view.go plugin_ui.go axonhub.resolvers.go model.resolvers.go ent.resolvers.go` out, ran gqlgen (regenerates `generated.go`/`models_gen.go` from the merged `.graphql` superset), restored the merged resolver files, ran pass 2 (stubs missing methods like `Systems`). Added `configurePluginGraphQL`/`graphqlTransactions` helpers to `graphql.go` (upstream's refactor, file is handwritten).
- **models-table grouping (React Compiler trap)**: upstream's `groupedRows`/`filteredSelectedRows` `useMemo([table])` froze on the initial empty data (tanstack v8 table instance is stable; the fork disables React Compiler) — reverted to the fork's recompute-every-render IIFE. This was caught only by browser verification, not by any gate.
- **models-catalog-prices.tsx (react-refresh)**: non-component exports (`selectStyle`, `offerKey`, `useReferencePriceFormat`, `defaultSelection` + `findOffer/needsRebind/defaultRequest` helpers) moved to the new `models-catalog-price-format.ts` (fork's established split pattern); `highlightMaskedCode` added to `code-highlight.ts` (delegating to the fork's `highlightCode`) because the fork's masked-code-block lacks upstream's export.
- **channels-columns**: restored the fork's extracted-cell structure (import from `channels-column-cells.tsx`); ported upstream's realtime provider badge + `getChannelRelayProtocols(..., settings?.realtime?.enabled)` into the fork's cells; the fork's StatusSwitchCell/QuotaCell already carried upstream's status dialog and quota-collapse features.
- **channels/data/channels.ts**: every query keeps BOTH the fork's `pooling` selection and upstream's `realtime` selection.
- **locales**: JSON-level merge, fork keys win, upstream additions kept (`models.import.*`, `channels.endpoints.qwenRealtime.*`, …).
- **users**: upstream's derived `canEdit` replaced the fork's `canEdit/setCanEdit` state; `isAdmin` checkbox gated by `isOwner` (mirrors backend `CanGrantAdmin`); `RotateAPIKey` is upstream's structure with the fork's broader personal-key rule (creator, owner, or system `write_api_keys` holder); `model_fetcher.FetchModels` keeps fork's KimiCode/ZCode branches over upstream's `previewModels` default.
- **models-provider rename**: fork's `models-provider.tsx` + `models-context.ts` layout kept; upstream's new `catalogImport` dialog type added.
- **endpoints dialog**: taken from upstream wholesale (it is a superset — includes the fork's Codex WebSocket logic); fork's direct-path `@lobehub/icons/es/Google/components/Mono.js` import restored (the barrel import breaks the build — lobehub-ui 5.39 dropped `Divider`, v0.2.27-class incident).
- **plugin parity**: `forkUpstreamParityVersion` bumped `1.0.0-beta9`→`1.0.0-beta10` (this merge tracks upstream's unreleased task/table/middleware surface).
- **Bundle budgets**: `modelsDialogs` 100→110 KiB raw / 25→27 KiB gzip with a dated comment.
- **Tests adapted to merged APIs**: upstream's new `realtime_routing_test.go`/`realtime_reconnect_test.go` pass `nil` PoolingGate; fork's api ws tests translated gorilla→coder; `CreateRequestExecution` call sites pass `""` reasoningEffort; `skipGraphqlTransaction` tests updated to the `*ast.OperationDefinition` signature; `channel-realtime.test.mjs`/`protocol-options.test.mjs` regexes adapted to prettier-formatted sources and the fork's extracted-cells file.
- **Known pre-existing (not from this merge)**: Dockerfile ldflags still carry `github.com/looplj/axonhub/...` version stamp (no-op on the fork; goreleaser sets the real values); `biz/email.go` IPv6 dial vet note; `stream_lifecycle_test.go` lostcancel note. Left untouched.

## Post-resolution anchor verification (merge of 2026-11-28, `043fa620b`)

All anchors re-checked in the merged tree, all present: `OwnerRule` 26, `CanRouteThroughChannel` 10,
`RouteGuard` 34, `enableSameChannelRetry` 7, `shared_with` 30, `myUsageStatsByUser` 4,
`manage_own_channels` 10, `usePresenceExitGuard` 3, `IsAdmin` 21, `CanGrantAdmin` 2,
`auth.signIn.links.signUp` in both base.json locales, fork ent entities (channelusagemonitorbinding,
apikeyprofiletemplate, channeloverridetemplate, publishrequest, datastorage, userusagestats) all present,
fork-only frontend files (access/pooling/zcode/share/route-guard/apikeys-context) all present,
`usage_monitor_visibility.go` + `channel_pooling.go` present in `internal/server/biz/`.

Browser verification (local profiling deploy, port 8090): dashboard, channels table, models grouped
table (3 developers · 6 models with fork labels), users table, plugins page, api-keys masked cells,
usage-monitor panels all render with no console errors after the models-table grouping fix.

## Prior merge (2026-11-21, `c2826aa42`): decisions log

Upstream highlights: URL-prefix serving (#3058), scheduled disable/enable by cron (#3050),
channel model-price sync from endpoints (#3038), configurable upstream stream idle timeout
(#2905), forceArrayStop transform option (#3017), Codex catalog version in model discovery
(#3045), Copilot reasoning signatures (#3035), plus dependency bumps (TS 6, eslint 10,
i18next 27, Go module updates).

- **Streaming timeouts (Hazard 3 hybrid):** upstream's `WithLLMTimeout`/`SelectLLMTimeout`
  middleware (#2905) subsumes the fork's decode-then-select design; took upstream's wiring in
  `routes.go`/`codex_routes.go`/`api/*` and layered the fork's handler-lifetime
  `context.WithCancel` back on top in `chat.go`/`playground.go`. Kept the fork's conservative
  idle default (120s, from the fork's original feature commit) and added upstream's
  `llm_stream_request_timeout` (1800s). Removed the fork's `newHTTPServer` (WriteTimeout: 0)
  in favor of upstream's `writeTimeout()` + per-route clearing; `server_test.go` now tests
  `writeTimeout()` semantics.
- **Upstream new files** arrived with `looplj` paths; all rewritten to `ldm2060` (30 files).
  Root/llm `go.mod` taken from upstream, module path rewritten, fork's `afero-s3`/`afero-webdav`
  replaces restored (they mirror upstream's real repos), `oliveagle/jsonpath` re-added by tidy.
- **channels queries:** `availability` (fork) + `scheduledDisable` (upstream) both in every
  Channel selection; upstream's `CHANNEL_QUERY_ROUTING_STATUS_SELECTION` included in the
  composed list node.
- **sign-up page:** kept the fork's design (`auth.signUp.*` keys); upstream's version links to
  `/terms` + `/privacy` routes that don't exist in the fork.
- **invite link:** kept the fork's `/invite?token=` route (upstream moved to `/sign-up?invite=`,
  which our sign-up route doesn't accept).
- **traces:** took upstream's `buildGUID` + `appPath` URLs (base-path correct; the gqlgen GUID
  int coercion accepts both forms).
- **apikeys-view-dialog:** deps array switched to upstream's `serverURL` (base-path aware).
- **providers.json / pnpm-lock.yaml:** taken from upstream (generated data; same provider sets).

## Post-merge fixes made while verifying (2026-11-21)

- `conf_test.go`: upstream's `TestLLMTimeoutConfig` table (came with #2905) expected the 600s
  idle default; updated the three default rows to the fork's 120s.
- `request_storage_boundary_test.go`: `CreateRequestExecution` grew a `reasoningEffort` arg
  (upstream #3052); test call sites pass `""`.
- `dashboard_usage_aggregates_test.go`: `UsageStatsByUser` calls now pass the fork's
  `projectID *objects.GUID` arg as `nil`.
- `channel_scheduled_disable_test.go`: the two stale-CAS tests are nondeterministic on Windows
  (coarse ~5ms clock makes the admin edit's `updated_at` equal the snapshot's, so the
  compare-and-set wrongly fires); the admin edit now bumps `updated_at` explicitly by 1ms.
- `middleware/llm_response_writer_test.go`: `TestUnlimitedLLMBlockedDownstreamWrites` skipped
  on Windows (loopback accepts the whole 16 MiB payload without blocking).
- Frontend TS6/eslint-10 fallout (upstream's CI skips the frontend build, so these surfaced
  only locally): dropped deprecated `baseUrl` from both tsconfigs (paths-only), added
  `"types": ["node"]` for the node:test file, widened two narrow `t:` prop types to
  `TFunction`, fixed 5 `no-useless-assignment` sites, `preserve-caught-error` in
  `audio-utils.ts`, moved `CRON_PRESETS`/`CRON_PRESET_LABEL_KEYS`/`TIMEZONE_OPTIONS`/
  `zoneOffsetLabel` out of the rules editor into `channel-auto-disable-shared.ts`
  (react-refresh), updated the cron-picker guard test to the new file, removed duplicate
  framer-motion imports in the two trace views, prettier on the touched files, and raised the
  `adminModels`/`modelsProvider` bundle budgets for this merge's data growth.
- llm module lint (fork `default: all` config, stricter than upstream's): blank line between
  file header and `package` in 5 upstream-new files (godoclint), blank line after embedded
  struct fields in 5 files (embeddedstructfieldcheck).

## Fork-only source files (459 files exist in `origin/unstable` but not `remote/unstable`)

Do not let the merge delete them. Known-legitimate upstream deletions are excluded from the
"must survive" list below (they are renames or upstream removals):
`.agent/rules/*` → `.agents/rules/*` (rename, fork rule docs must survive at the new path),
`plugin/**` (removed upstream), `.trae/rules/all.md`, `.windsurf/rules/all.md`.

Fork-only Go/TS files that must survive (spot list, full list via
`git diff --name-only remote/unstable origin/unstable --diff-filter=A`):

- `frontend/src/features/channels/data/access.ts`, `shared.ts`, `pooling.ts`, `zcode.ts`, `kimicode.ts`
- `frontend/src/features/channels/components/channel-client-restriction.tsx`, `channel-pooling-settings.tsx`,
  `channel-quota-monitor-binding.tsx`, `channels-share-dialog.tsx`, `channels-personal-buttons.tsx`
- `frontend/src/features/channels/personal.tsx`, `personal-channel-source.ts`
- `frontend/src/features/apikeys/context/apikeys-context.ts`, `components/apikeys-active-profile-cell.tsx`
- `frontend/src/features/dashboard/components/user-usage-bar-chart.tsx`, `weekly-usage-line-chart.tsx`, `review-queue.tsx`
- `frontend/src/features/models/data/model-icon-*.generated.ts`, `hooks/use-developer-label.ts`
- `frontend/src/features/oauth-applications/**`
- `frontend/src/features/auth/invite/**`, `reset-password/**`, `verify-email/**`, `components/turnstile-widget.tsx`

## Anchor table (grep-able)

| Fork feature | Anchor(s) |
|---|---|
| Owner-first Ent privacy policies | `OwnerRule` |
| Channel access / routing gate | `CanRouteThroughChannel` |
| Same-channel retry setting | `enableSameChannelRetry` |
| Channel sharing | `shared_with` |
| Per-monitor / per-channel provider quota | `channel_provider_quota_hook.go`, `provider_quota/`, `zhipu_checker.go` |
| Usage monitors + header quota popover | `quota-window-display.tsx`, `usage-monitor` |
| Custom API-key profiles | `apikeys-active-profile-cell`, `apikeys-context` |
| Personal dashboard scoping | `myUsageStatsByUser`, `myDailyUsageStatsByUser` |
| Sign-up link i18n | `signIn.links.signUp` |
| Client restriction / concurrency | `clientRestriction`, `concurrencyLimit` |
| Project/module nav gating | `use-ensure-selected-project` |
| ZCode coding-plan signing | `zcode`, `coding-plan` |
| Admin identity decoupled from scopes (579199e05) | `IsAdmin`, `CanGrantAdmin` |
| Channel pooling member share by API-key ownership (2b386e950) | `channel_pooling.go` |
| Battery panel monitor visibility (ed64579f5) | `usage_monitor_visibility.go` |
| Usage monitor estimate windows (2109c8710 et al.) | `estimateWindows`, `estimate` |
| Kimi-code reverse proxy (0a63f3a5d) | `kimicode.go` |
| Radix exit-animation guard (60f388e8f) | `usePresenceExitGuard` |
| OIDC http redirect URIs (5113f3cbf) | `allowHttpRedirect` |
| manage_own_channels edit-own (21439cc28) | `manage_own_channels` |
| Desktop updater key gating (47628fa78) | `desktop-release.yml` updater signing |
| Public mail token privacy bypass (94a8fdd53) | `WithSystemBypass` |
| History kept after API-key deletion (d6f1d171a) | `SkipSoftDelete`, `apikeys.dialogs.delete.description`, `analytics_deleted_api_key_test.go` |
| Channel-level per-user concurrency (ec98fd0c3) | `maxConcurrentPerUser`, `channelUserConcurrencyKey` |
| Channel min input tokens (86b2db24b) | `MinInputTokens`, `minInputTokens`, `candidates_input_tokens.go` |
| Channel max input tokens (2026-12-19) | `MaxInputTokens`, `maxInputTokens`, `WithInputTokensSelector` |
| Quota attribution split (2026-12-26 watchlist) | `monitorBindingChannelIDs`, `boundByMonitor`, `monitorCostChannelIDs`, `usageMonitorQuotaLimits`, `monitorQuotaLimits`, `quotaMonitorBindingConditionResolver.Operator` |
| Per-user concurrency internals (2026-12-26 watchlist) | `userMu`, `userInFlight`, `channelUserKey`, `TryAcquireUser`, `ReleaseUser`, `UserInFlight` |
| WebSocket keepalive/admission (2026-12-26 watchlist) | `startKeepaliveProbe`, `webSocketKeepaliveIntervalSeconds`, `AcquireWebSocketConcurrency`, `WithResponsesWarmupAccepted` |
| Admin request scope (2026-12-26 watchlist) | `isAdminScope`, `adminScope`, `scopeToSelectedProject` |
| GitHub Copilot Anthropic default endpoint (2026-12-26 watchlist) | `TypeGithubCopilot`, `channel_endpoint.go` |
| ZCode custom Anthropic endpoint (2026-12-26 watchlist) | `PlatformZCode`, `case channel.TypeZcode` |
| Channel enum union (2026-12-26 watchlist) | `TypeOpenaiImageGeneration`, `TypeZcode`, `TypeKimiCode`, `TypeOpencode`, `TypeOpencodeResponses`, `TypeOpencodeAnthropic` |
| Execution reasoning effort (fork-only helpers in biz/request.go) | `executionReasoningEffort`, `transformerMetadataKeyOutputConfigEffort` |
| Module path | `github.com/ldm2060/axonhub` (and absence of `github.com/looplj/axonhub`) |

## Post-resolution anchor verification (merge of 2026-11-21, `c2826aa42`)

All anchors re-checked in the merged working tree, all present:

| Anchor | count (files) |
|---|---|
| `OwnerRule` | 32 |
| `CanRouteThroughChannel` | 13 |
| `RouteGuard` | 37 |
| `enableSameChannelRetry` | 11 |
| `shared_with` | 39 |
| `myUsageStatsByUser` | 7 |
| `manage_own_channels` | 14 |
| `usePresenceExitGuard` | 3 |
| `auth.signIn.links.signUp` (2 locale files) | 2 |
| Fork ent entities (`channelusagemonitorbinding`, `apikeyprofiletemplate`, `channeloverridetemplate`, `publishrequest`, `datastorage`, `userusagestats`, `usagemonitorchannel`) | all present |
| Fork-only frontend files (access/pooling/zcode/share/invite/route-guard/...) | all present |

Hazard 2: upstream added **no** migrations in this merge (`git diff HEAD...MERGE_HEAD --
internal/ent/migrate/` empty); `internal/build/VERSION` stays `v0.2.40` (upstream's
`v1.0.0-beta9` not taken).

## Fork adaptations confirmed after the merge

- Module path: `grep -rl 'github.com/looplj/axonhub' --include=*.go --include=*.mod --include=*.yml` → empty
  (147 files rewritten; `plugins/registry.json` external plugin URLs and `replace ... => github.com/looplj/*`
  mirrors deliberately left alone).
- Dockerfile frontend-builder keeps `RUN pnpm exec vite build --emptyOutDir --outDir /build/dist`.
- `cmd/axonhub-desktop/go.mod` (new upstream module) needed the fork's five `replace` directives copied in —
  a nested module does not inherit them.
- `cmd/axonhub-desktop/mygo.config.ts` update channel repointed to `ldm2060/axonhub`.
- Ent policies still begin with `scopes.OwnerRule()`; `internal/ent/schema/api_key.go` identical to ours.
- Dashboard helper implementations still live in `dashboard_cache.go` / `dashboard_channel_stats.go` /
  `dashboard_usage_aggregates.go`, not in a `*.resolvers.go`.

## Deliberate upstream-wins decisions (fork had no competing implementation)

- `react-day-picker` 9.7.0 → 10.0.2: migrated the four v9 call sites (`day_selected` → `selected`,
  `initialFocus` → `autoFocus`).
- `eslint-plugin-react-hooks` 5.2.0 → 7.1.1: the 14 new React-Compiler rules are switched off in
  `frontend/eslint.config.js` with a comment; classic `rules-of-hooks` + `exhaustive-deps` stay on.
- Anthropic unknown `finish_reason` now maps to `end_turn` (upstream #3007/#3008); the fork's
  passthrough assertions were updated — Anthropic's `stop_reason` is a closed set.
- Upstream's terminal-update response-header persistence (#2993) replaced the fork's
  `middleware.WithResponseHeaders`; the middleware and its test are deleted, and the fork's
  `stream_delivery_headers_test.go` keeps its coverage with a local writer wrapper.
- `plugin/**` (examples, dev docs, the old `plugin/scripts/pack-plugin`) deleted by upstream; the
  runtime plugin system lives in `internal/server/plugin/` and is intact.
- Pprof: upstream's `internal/server/pprof.go` (loopback-validated `addr`) replaced the fork's inline
  `Host`/`Port` server in `server.go`; `conf/conf.go` keeps only upstream's `server.pprof.addr` default.

## Fork fixes made while resolving

- `biz.ClientRestrictionChecker.CheckClientRestriction`: an unset level now means "off" instead of
  denying every channel. `normalizeRetryPolicy` only runs on the write path, so a policy read straight
  from settings could carry `""` and take routing down entirely.
- `requestResolver.RequestBody` / `requestExecutionResolver.RequestBody`: re-query the hidden storage
  metadata (`Select(FieldProjectID, FieldDataStorageID, FieldRequestBodyChunked, FieldRequestBody)`)
  as upstream's `7af565b5d` does — entgql's `collectField` only selects GraphQL-visible columns, so
  `RequestBodyChunked` was always false in resolvers and `LoadRequestBody` returned the raw manifest.
- `inbound_stream.go`: kept the fork's deferred tool-call start and layered upstream's
  `anthropicToolBlockID` normalization on top.
