// 职责: 验证渠道级单用户并发上限的隔离、释放、错误分类和故障切换行为。
// 关联文件:
//
//	internal/server/orchestrator/channel_user_concurrency.go
//	internal/server/orchestrator/channel_limiter_manager.go
//	internal/server/orchestrator/orchestrator.go
//
// 遵循的 Rules:
//
//	.agents/rules/go-general.md
package orchestrator

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ldm2060/axonhub/internal/authz"
	"github.com/ldm2060/axonhub/internal/contexts"
	"github.com/ldm2060/axonhub/internal/ent"
	"github.com/ldm2060/axonhub/internal/ent/channel"
	"github.com/ldm2060/axonhub/internal/ent/enttest"
	"github.com/ldm2060/axonhub/internal/objects"
	"github.com/ldm2060/axonhub/internal/server/biz"
	"github.com/ldm2060/axonhub/llm"
	"github.com/ldm2060/axonhub/llm/httpclient"
	"github.com/ldm2060/axonhub/llm/pipeline"
	"github.com/ldm2060/axonhub/llm/transformer/openai"
)

func channelWithUserLimit(id int, name string, limit int64) *biz.Channel {
	return &biz.Channel{Channel: &ent.Channel{
		ID:   id,
		Name: name,
		Settings: &objects.ChannelSettings{
			RateLimit: &objects.ChannelRateLimit{MaxConcurrentPerUser: lo.ToPtr(limit)},
		},
	}}
}

func TestChannelUserConcurrencyMiddleware_PerUserIsolationAndRelease(t *testing.T) {
	t.Parallel()

	manager := NewChannelLimiterManager()
	firstChannel := channelWithUserLimit(1, "first", 1)
	outbound := newTestOutbound(firstChannel)
	middleware := withChannelUserConcurrency(outbound, manager).(*channelUserConcurrencyMiddleware)
	userCtx := contexts.WithPrincipalUser(t.Context(), &ent.User{ID: 7})

	_, err := middleware.OnOutboundRawRequest(userCtx, &httpclient.Request{})
	require.NoError(t, err)
	require.Equal(t, 1, manager.UserInFlight(firstChannel.ID, "user:7"))

	_, err = middleware.OnOutboundRawRequest(userCtx, &httpclient.Request{})
	require.ErrorIs(t, err, ErrLocalUserConcurrencyExhausted)
	assert.Equal(t, http.StatusTooManyRequests, ExtractStatusCodeFromError(err))

	otherUser := contexts.WithPrincipalUser(t.Context(), &ent.User{ID: 8})
	otherMiddleware := withChannelUserConcurrency(newTestOutbound(firstChannel), manager).(*channelUserConcurrencyMiddleware)
	_, err = otherMiddleware.OnOutboundRawRequest(otherUser, &httpclient.Request{})
	require.NoError(t, err, "another user must have an independent budget")
	require.Equal(t, 1, manager.UserInFlight(firstChannel.ID, "user:8"))

	_, err = middleware.OnOutboundLlmResponse(userCtx, &llm.Response{})
	require.NoError(t, err)
	require.Zero(t, manager.UserInFlight(firstChannel.ID, "user:7"))
	require.Equal(t, 1, manager.UserInFlight(firstChannel.ID, "user:8"))

	_, err = middleware.OnOutboundRawRequest(userCtx, &httpclient.Request{})
	require.NoError(t, err, "released slot must be reusable")
	middleware.OnOutboundRawError(userCtx, errors.New("upstream failure"))
	require.Zero(t, manager.UserInFlight(firstChannel.ID, "user:7"))
}

func TestChannelUserConcurrencyMiddleware_StreamCloseReleases(t *testing.T) {
	t.Parallel()

	manager := NewChannelLimiterManager()
	channel := channelWithUserLimit(2, "stream", 1)
	middleware := withChannelUserConcurrency(newTestOutbound(channel), manager).(*channelUserConcurrencyMiddleware)
	ctx := contexts.WithPrincipalUser(t.Context(), &ent.User{ID: 9})

	_, err := middleware.OnOutboundRawRequest(ctx, &httpclient.Request{})
	require.NoError(t, err)
	wrapped, err := middleware.OnOutboundLlmStream(ctx, &emptyResponseStream{})
	require.NoError(t, err)
	require.NoError(t, wrapped.Close())
	require.Zero(t, manager.UserInFlight(channel.ID, "user:9"))
}

func TestChannelUserConcurrencyMiddleware_APIKeyIdentity(t *testing.T) {
	t.Parallel()

	t.Run("owner fallback shares the user budget", func(t *testing.T) {
		t.Parallel()

		manager := NewChannelLimiterManager()
		channel := channelWithUserLimit(3, "key-owner", 1)
		middleware := withChannelUserConcurrency(newTestOutbound(channel), manager).(*channelUserConcurrencyMiddleware)
		ctx := contexts.WithAPIKey(t.Context(), &ent.APIKey{ID: 10, UserID: 7})

		_, err := middleware.OnOutboundRawRequest(ctx, &httpclient.Request{})
		require.NoError(t, err)
		require.Equal(t, 1, manager.UserInFlight(channel.ID, "user:7"))

		userCtx := contexts.WithPrincipalUser(ctx, &ent.User{ID: 7})
		_, err = middleware.OnOutboundRawRequest(userCtx, &httpclient.Request{})
		require.ErrorIs(t, err, ErrLocalUserConcurrencyExhausted)
	})

	t.Run("ownerless keys are independent", func(t *testing.T) {
		t.Parallel()

		manager := NewChannelLimiterManager()
		channel := channelWithUserLimit(4, "service-keys", 1)
		middleware := withChannelUserConcurrency(newTestOutbound(channel), manager).(*channelUserConcurrencyMiddleware)
		first := contexts.WithAPIKey(t.Context(), &ent.APIKey{ID: 11})
		second := contexts.WithAPIKey(t.Context(), &ent.APIKey{ID: 12})

		_, err := middleware.OnOutboundRawRequest(first, &httpclient.Request{})
		require.NoError(t, err)
		_, err = middleware.OnOutboundRawRequest(second, &httpclient.Request{})
		require.NoError(t, err)
		require.Equal(t, 1, manager.UserInFlight(channel.ID, "api_key:11"))
		require.Equal(t, 1, manager.UserInFlight(channel.ID, "api_key:12"))
	})
}

func TestChannelUserConcurrencyError_IsLocalAdmission(t *testing.T) {
	t.Parallel()

	channel := channelWithUserLimit(5, "local", 1)
	err := newLocalUserConcurrencyExhaustedError(channel, "user:1", 1)
	require.True(t, isLocalAdmissionError(err))
	require.False(t, newTestOutbound(channel).CanRetry(err), "same-channel retry cannot resolve a local cap")

	state := &PersistenceState{
		CurrentCandidateIndex: 0,
		ChannelModelsCandidates: []*ChannelModelsCandidate{
			{Channel: channel},
			{Channel: channelWithUserLimit(6, "backup", 1)},
		},
	}
	require.True(t, (&PersistentOutboundTransformer{state: state}).HasMoreChannels(), "local cap must allow failover")
}

func TestChatCompletionOrchestrator_Process_UserConcurrencyFailsOver(t *testing.T) {
	ctx := authz.WithTestBypass(context.Background())
	client := enttest.NewEntClient(t, "sqlite3", "file:ent?mode=memory&_fk=0")
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	ctx = ent.NewContext(ctx, client)
	project := createTestProject(t, ctx, client)
	ctx = contexts.WithProjectID(ctx, project.ID)
	ctx = contexts.WithPrincipalUser(ctx, &ent.User{ID: 7})

	firstRow, err := client.Channel.Create().
		SetType(channel.TypeOpenai).
		SetName("capped").
		SetBaseURL("https://capped.example/v1").
		SetCredentials(objects.ChannelCredentials{APIKey: "capped-key"}).
		SetSupportedModels([]string{"gpt-4"}).
		SetDefaultTestModel("gpt-4").
		Save(ctx)
	require.NoError(t, err)
	secondRow, err := client.Channel.Create().
		SetType(channel.TypeOpenai).
		SetName("backup").
		SetBaseURL("https://backup.example/v1").
		SetCredentials(objects.ChannelCredentials{APIKey: "backup-key"}).
		SetSupportedModels([]string{"gpt-4"}).
		SetDefaultTestModel("gpt-4").
		Save(ctx)
	require.NoError(t, err)

	channelService, requestService, systemService, usageLogService := setupTestServices(t, client)
	require.NoError(t, systemService.SetRetryPolicy(ctx, &biz.RetryPolicy{
		Enabled: true, MaxChannelRetries: 1, MaxSingleChannelRetries: 0,
		LoadBalancerStrategy: biz.LoadBalancerStrategyFailover,
	}))

	firstOutbound, err := openai.NewOutboundTransformer(firstRow.BaseURL, firstRow.Credentials.APIKey)
	require.NoError(t, err)
	secondOutbound, err := openai.NewOutboundTransformer(secondRow.BaseURL, secondRow.Credentials.APIKey)
	require.NoError(t, err)
	first := &biz.Channel{Channel: firstRow, Outbound: firstOutbound}
	first.Settings = &objects.ChannelSettings{RateLimit: &objects.ChannelRateLimit{MaxConcurrentPerUser: lo.ToPtr(int64(1))}}
	second := &biz.Channel{Channel: secondRow, Outbound: secondOutbound}

	manager := NewChannelLimiterManager()
	require.True(t, manager.TryAcquireUser(first.ID, "user:7", 1), "occupy the only slot on the first channel")
	defer manager.ReleaseUser(first.ID, "user:7")

	executor := &mockExecutor{response: &httpclient.Response{
		StatusCode: http.StatusOK,
		Headers:    http.Header{"Content-Type": []string{"application/json"}},
		Body:       buildMockOpenAIResponse("chatcmpl-backup", "gpt-4", "backup response", 5, 10),
	}}
	orchestrator := &ChatCompletionOrchestrator{
		channelSelector:       &staticChannelSelector{candidates: channelsToTestCandidates([]*biz.Channel{first, second}, "gpt-4")},
		Inbound:               openai.NewInboundTransformer(),
		RequestService:        requestService,
		ChannelService:        channelService,
		PromptProvider:        &stubPromptProvider{},
		SystemService:         systemService,
		UsageLogService:       usageLogService,
		PipelineFactory:       pipeline.NewFactory(executor),
		ModelMapper:           NewModelMapper(),
		channelLimiterManager: manager,
		Middlewares:           []pipeline.Middleware{},
	}

	result, err := orchestrator.Process(ctx, buildTestRequest("gpt-4", "hello", false))
	require.NoError(t, err)
	require.NotNil(t, result.ChatCompletion)
	assert.Equal(t, second.ID, result.Route.ChannelID)
	assert.EqualValues(t, 1, executor.requestCalls.Load(), "capped channel must not reach upstream")
	assert.Zero(t, manager.UserInFlight(second.ID, "user:7"), "successful failover must release its slot")
}
