package gql

// 职责: 清理使用监控配额限制中的周期额度估算，确保只有显式归因渠道才能返回估算值。
// 关联文件:
//   internal/server/gql/ent.resolvers.go
//   internal/server/biz/usage_monitor_period_quota.go
//   internal/ent/usagemonitorchannel.go
// 遵循的 Rules:
//   .agents/rules/quota-header-monitors.md
// 注意事项:
//   旧版轮询可能已把 periodCost/periodQuota 写入数据库；未绑定归因渠道时必须在序列化前剥离，避免陈旧估算继续显示。

import (
	"maps"

	"github.com/ldm2060/axonhub/internal/ent"
)

// usageMonitorQuotaLimits removes stale log-derived period estimates from
// monitors without an explicit attribution channel. The stored maps are copied
// before mutation so the Ent object and cache remain unchanged.
func usageMonitorQuotaLimits(monitor *ent.UsageMonitorChannel) []map[string]any {
	if monitor.ChannelID != nil || len(monitor.QuotaLimits) == 0 {
		return monitor.QuotaLimits
	}

	limits := make([]map[string]any, len(monitor.QuotaLimits))
	for i, stored := range monitor.QuotaLimits {
		limit := maps.Clone(stored)
		delete(limit, "periodCost")
		delete(limit, "periodQuota")
		limits[i] = limit
	}
	return limits
}
