---
alwaysApply: false
globs: "frontend/src/components/quota-badges.tsx, frontend/src/features/usage-monitor/**/*.ts, frontend/src/features/usage-monitor/**/*.tsx, internal/server/biz/usage_monitor*.go, internal/server/biz/usage_monitor/**/*.go, internal/server/biz/provider_quota*.go, internal/server/gql/ent.resolvers.go"
---

# Header Quota Popover and Usage Monitors

This fork surfaces **user-added quota monitors** (custom and template) in the header battery popover. Upstream only lists built-in `provider_quota_status` checkers. Do not drop this bridge on merge.

## Two stores, one popover

| Store | Source | Header row |
|---|---|---|
| `provider_quota_status` | Built-in checkers (`channel.providerQuotaStatus`) | `QuotaRow` |
| `usage_monitor_channels` | `/admin/usage-monitor` (builtin / custom / template) | `MonitorQuotaRow` |

`QuotaBadges` always queries `useUsageMonitorChannels` and lists every monitor the server returns. **Do not gate monitors on a bound channel, credentials, `quotaReady`, or any other "activation" prerequisite.** A monitor the user added must appear even when polling is in error.

The header entry itself must also not be wrapped in a global `read_channels` guard. Channel visibility already allows authenticated users to read published and their own channels without that scope, and the server applies the existing channel visibility/access filters to built-in provider quotas and usage monitors. A coarse guard makes public-channel quotas impossible to query while leaving the filtering contract intact.

## Per-user visibility (fork rule)

`usageMonitorChannelsList` returns only the monitors the caller may see (`filterMonitorsByChannelAccess`): a monitor is listed when the caller can route through at least one channel its quota belongs to — their own, published, shared with them, or pooled with them — or when the caller is the one who added it. The system owner, admins, and principals without a user keep the full list.

"该监控对应的渠道" for visibility uses active `ChannelUsageMonitorBinding` rows first; only when no binding row exists does the legacy monitor `channelID` apply; otherwise the enabled channels of the monitor's `providerType`, plus any channel whose `pooling.monitorId` points at the monitor. Explicit binding rows are authoritative for visibility and must not be widened by same-provider channels. This visibility set is **not** the period-quota estimator's cost-attribution set. Keep the gate server-side: the popover renders whatever the list returns, and a client-side copy would leave another account's quota readable in the GraphQL response.

## Template badges

Monitor cards on `/admin/usage-monitor` render parsed fields with `SharedFieldRenderer` + `BadgeDisplay` (`displayFields.badge` / `badgePresets`). The header popover **must reuse that renderer**. Do not reimplement text fields as plain `{String(f.value)}` — that drops Plan / Access Type / Chat TRUE gradient badges.

## Period quota estimates on templates

`fillMonitorPeriodQuotaEstimates` prices each derived limit window the same way built-in checkers do (`periodCost` / `periodQuota`). Cost attribution:

1. The monitor's explicit estimate attribution `channelID`.
2. No `channelID` means no period quota estimate, including template monitors.
3. `ChannelUsageMonitorBinding` and `providerType` never substitute for the attribution channel.
4. `channelID` is nullable but required in the usage-monitor schema.
   `normalizeChannel` in `frontend/src/features/usage-monitor/data/usage-monitor.ts`
   must copy `raw.channelID` into the Zod input. When this field was optional, an
   omission compiled and silently made the header strip every monitor's period
   estimate. The regression tests in `frontend/src/components/quota-badges.test.mjs`
   must execute normalization and prove that a bound monitor renders `periodQuota`
   while an unbound monitor still hides stale estimates.

`ChannelUsageMonitorBinding` controls channel quota readiness and monitor visibility only. A custom or template monitor whose attribution channel is "Not bound" must not show an estimated period quota. Stale `periodCost` / `periodQuota` values persisted by older polls must be stripped when `channelID` is absent.

`DeriveQuotaStatus` must stamp `Window` + `PeriodStart` on Codex / MiniMax / OpenCode Go / xAI / Cline (and any similar windowed template) so the estimator has a period to query. Iterate windows with a **slice**, never `for range` over a map — map order scrambles popover labels.

The GraphQL `Map` scalar for `quotaLimits` is `{ items: [...] }`. The `QuotaLimits` resolver returns that wrapper; it must not panic. Frontend `parseQuotaLimits` reads `quotaLimits.items`.

## Embed order

The production UI is `go:embed` of `frontend/dist`. After frontend changes: stop `axonhub.exe` if it holds `dist`, build the frontend, then `go build -o axonhub.exe ./cmd/axonhub/`. Building the binary first embeds a stale UI.
