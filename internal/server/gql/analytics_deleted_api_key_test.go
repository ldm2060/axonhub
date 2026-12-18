// 职责: 验证软删除 API Key 后，分析维度仍保留其历史用量并归属到对应用户。
// 关联文件:
//
//	internal/server/gql/analytics_helpers.go
//	internal/server/biz/api_key.go
//
// 遵循的 Rules:
//
//	.agents/rules/go-general.md
package gql

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ldm2060/axonhub/internal/authz"
	"github.com/ldm2060/axonhub/internal/ent"
	"github.com/ldm2060/axonhub/internal/ent/channel"
	"github.com/ldm2060/axonhub/internal/ent/enttest"
	"github.com/ldm2060/axonhub/internal/objects"
	"github.com/ldm2060/axonhub/internal/server/biz"
)

func TestAnalyticsKeepsDeletedAPIKeyUsageByUser(t *testing.T) {
	client := enttest.NewEntClient(t, "sqlite3", "file:analytics-deleted-api-key?mode=memory&_fk=0")
	defer client.Close()

	ctx := authz.WithTestBypass(ent.NewContext(t.Context(), client))
	resolver := &queryResolver{&Resolver{
		client:        client,
		systemService: biz.NewSystemService(biz.SystemServiceParams{Ent: client}),
	}}

	ch, err := client.Channel.Create().
		SetType(channel.TypeOpenaiFake).
		SetName("Deleted key channel").
		SetStatus(channel.StatusEnabled).
		SetSupportedModels([]string{"analytics-model"}).
		SetDefaultTestModel("analytics-model").
		SetCredentials(objects.ChannelCredentials{}).
		Save(ctx)
	require.NoError(t, err)

	user, err := client.User.Create().
		SetEmail("deleted-key-owner@example.com").
		SetPassword("password").
		SetFirstName("Key").
		SetLastName("Owner").
		Save(ctx)
	require.NoError(t, err)

	apiKey, err := client.APIKey.Create().
		SetKey("deleted-analytics-key").
		SetName("Deleted Key").
		SetUserID(user.ID).
		Save(ctx)
	require.NoError(t, err)

	_, err = client.UsageLog.Create().
		SetRequestID(0).
		SetAPIKeyID(apiKey.ID).
		SetChannelID(ch.ID).
		SetModelID("analytics-model").
		SetPromptTokens(10).
		SetCompletionTokens(5).
		SetTotalTokens(15).
		SetTotalCost(1).
		Save(ctx)
	require.NoError(t, err)

	// Soft-delete the key the same way deleteAPIKey does.
	require.NoError(t, client.APIKey.DeleteOneID(apiKey.ID).Exec(ctx))

	userStats, err := resolver.AnalyticsDimensionStats(ctx, nil, "user")
	require.NoError(t, err)
	require.Len(t, userStats, 1)
	require.Equal(t, user.ID, mustGUIDID(t, userStats[0].ID))
	require.Equal(t, 1, userStats[0].RequestCount)
	require.Equal(t, 15, userStats[0].TotalTokens)

	apiKeyStats, err := resolver.AnalyticsDimensionStats(ctx, nil, "apiKey")
	require.NoError(t, err)
	require.Len(t, apiKeyStats, 1)
	require.Equal(t, apiKey.ID, mustGUIDID(t, apiKeyStats[0].ID))
	require.Equal(t, "Deleted Key", apiKeyStats[0].Name)
	require.Equal(t, 15, apiKeyStats[0].TotalTokens)

	// Filtering by the owner must still resolve the deleted key's usage logs.
	filtered, err := resolver.AnalyticsDimensionStats(ctx, &AnalyticsFilter{
		UserIDs: []*objects.GUID{{Type: ent.TypeUser, ID: user.ID}},
	}, "user")
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	require.Equal(t, 15, filtered[0].TotalTokens)
}

func mustGUIDID(t *testing.T, raw string) int {
	t.Helper()
	id, err := strconv.Atoi(raw)
	require.NoError(t, err)

	return id
}
