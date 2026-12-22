// 职责: 验证使用监控的周期额度估算只返回给显式绑定归因渠道的监控。
// 关联文件:
//   internal/server/gql/usage_monitor_quota_limits.go
//   internal/server/gql/ent.resolvers.go
// 遵循的 Rules:
//   .agents/rules/quota-header-monitors.md
// 注意事项:
//   未绑定归因渠道时要剥离旧估算，但不能修改 Ent 对象中保存的原始映射。

package gql

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ldm2060/axonhub/internal/ent"
)

func TestUsageMonitorQuotaLimitsRequireAttributionChannel(t *testing.T) {
	stored := []map[string]any{{
		"window":      "monthly",
		"usageRatio":  0.37,
		"periodCost":  12.5,
		"periodQuota": 33.75,
	}}

	t.Run("unbound monitor hides stale estimates without mutating stored limits", func(t *testing.T) {
		monitor := &ent.UsageMonitorChannel{QuotaLimits: stored}
		limits := usageMonitorQuotaLimits(monitor)

		require.Len(t, limits, 1)
		require.NotContains(t, limits[0], "periodCost")
		require.NotContains(t, limits[0], "periodQuota")
		require.Equal(t, 0.37, limits[0]["usageRatio"])
		require.Equal(t, 12.5, stored[0]["periodCost"])
		require.Equal(t, 33.75, stored[0]["periodQuota"])
	})

	t.Run("bound monitor keeps estimates", func(t *testing.T) {
		channelID := 23
		monitor := &ent.UsageMonitorChannel{ChannelID: &channelID, QuotaLimits: stored}
		limits := usageMonitorQuotaLimits(monitor)

		require.Equal(t, stored, limits)
	})
}
