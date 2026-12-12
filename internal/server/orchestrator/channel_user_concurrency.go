// 职责: 执行渠道内单用户并发准入，并在响应、流结束或错误时释放名额。
// 关联文件:
//
//	internal/server/orchestrator/channel_limiter_manager.go
//	internal/server/orchestrator/connection_tracking.go
//	internal/server/orchestrator/orchestrator.go
//
// 遵循的 Rules:
//
//	.agents/rules/go-general.md
//
// 注意事项:
//
//	超限是本地准入拒绝，不能触发上游冷却或同渠道重试，但允许切换到其他渠道。
package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/ldm2060/axonhub/internal/contexts"
	"github.com/ldm2060/axonhub/internal/log"
	"github.com/ldm2060/axonhub/internal/server/biz"
	"github.com/ldm2060/axonhub/llm"
	"github.com/ldm2060/axonhub/llm/httpclient"
	"github.com/ldm2060/axonhub/llm/pipeline"
	"github.com/ldm2060/axonhub/llm/streams"
)

var ErrLocalUserConcurrencyExhausted = errors.New("local channel per-user concurrency exhausted")

// LocalUserConcurrencyExhaustedError represents a local per-channel, per-user
// admission rejection. The synthetic 429 is transformed into the client's
// native error shape, while the typed wrapper keeps retry and health code from
// treating it as an upstream failure.
type LocalUserConcurrencyExhaustedError struct {
	ChannelID   int
	ChannelName string
	UserKey     string
	Limit       int64

	httpErr *httpclient.Error
}

func newLocalUserConcurrencyExhaustedError(channel *biz.Channel, userKey string, limit int64) *LocalUserConcurrencyExhaustedError {
	message := fmt.Sprintf("channel %s reached the per-user concurrency limit %d; please retry shortly", channel.Name, limit)
	body, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"code":    "channel_user_concurrency_exceeded",
			"message": message,
			"type":    "rate_limit_error",
		},
	})

	return &LocalUserConcurrencyExhaustedError{
		ChannelID:   channel.ID,
		ChannelName: channel.Name,
		UserKey:     userKey,
		Limit:       limit,
		httpErr: &httpclient.Error{
			StatusCode: http.StatusTooManyRequests,
			Status:     http.StatusText(http.StatusTooManyRequests),
			Body:       body,
		},
	}
}

func (e *LocalUserConcurrencyExhaustedError) Error() string {
	return fmt.Sprintf("channel %q (id=%d) local per-user concurrency exhausted", e.ChannelName, e.ChannelID)
}

func (e *LocalUserConcurrencyExhaustedError) Unwrap() []error {
	return []error{ErrLocalUserConcurrencyExhausted, e.httpErr}
}

func isLocalUserConcurrencyExhaustedError(err error) bool {
	var concurrencyErr *LocalUserConcurrencyExhaustedError
	return errors.As(err, &concurrencyErr)
}

// channelUserConcurrencyKey identifies the user a request acts as. API-key
// requests fall back to the key owner when the principal user was not loaded;
// ownerless service-account keys receive independent key-level budgets.
func channelUserConcurrencyKey(ctx context.Context) (string, bool) {
	if user, ok := contexts.GetActingUser(ctx); ok && user != nil {
		return "user:" + strconv.Itoa(user.ID), true
	}

	if apiKey, ok := contexts.GetAPIKey(ctx); ok && apiKey != nil {
		if apiKey.UserID > 0 {
			return "user:" + strconv.Itoa(apiKey.UserID), true
		}
		return "api_key:" + strconv.Itoa(apiKey.ID), true
	}

	return "", false
}

func withChannelUserConcurrency(outbound *PersistentOutboundTransformer, manager *ChannelLimiterManager) pipeline.Middleware {
	return &channelUserConcurrencyMiddleware{outbound: outbound, manager: manager}
}

type channelUserConcurrencyMiddleware struct {
	pipeline.DummyMiddleware

	outbound *PersistentOutboundTransformer
	manager  *ChannelLimiterManager

	current atomic.Pointer[userConcurrencySlot]
}

type userConcurrencySlot struct {
	once    sync.Once
	userKey string
	release func()
}

func (m *channelUserConcurrencyMiddleware) Name() string { return "channel-user-concurrency" }

func (m *channelUserConcurrencyMiddleware) OnOutboundRawRequest(ctx context.Context, request *httpclient.Request) (*httpclient.Request, error) {
	channel := m.outbound.GetCurrentChannel()
	if m.manager == nil || channel == nil || channel.Settings == nil || channel.Settings.RateLimit == nil {
		return request, nil
	}

	limit := channel.Settings.RateLimit.MaxConcurrentPerUser
	if limit == nil || *limit <= 0 {
		return request, nil
	}

	userKey, ok := channelUserConcurrencyKey(ctx)
	if !ok {
		return request, nil
	}

	if !m.manager.TryAcquireUser(channel.ID, userKey, *limit) {
		log.Debug(ctx, "channel per-user concurrency limit reached, rejecting request",
			log.Int("channel_id", channel.ID),
			log.String("channel_name", channel.Name),
			log.String("user", userKey),
			log.Int64("limit", *limit),
		)
		return nil, newLocalUserConcurrencyExhaustedError(channel, userKey, *limit)
	}

	m.current.Store(&userConcurrencySlot{userKey: userKey, release: func() {
		m.manager.ReleaseUser(channel.ID, userKey)
	}})

	return request, nil
}

func (m *channelUserConcurrencyMiddleware) OnOutboundLlmResponse(ctx context.Context, response *llm.Response) (*llm.Response, error) {
	m.releaseCurrent(ctx)
	return response, nil
}

func (m *channelUserConcurrencyMiddleware) OnOutboundLlmStream(ctx context.Context, stream streams.Stream[*llm.Response]) (streams.Stream[*llm.Response], error) {
	slot := m.current.Load()
	if slot == nil {
		return stream, nil
	}

	return &channelUserConcurrencyStream{
		Stream:  stream,
		release: func() { m.releaseSlot(ctx, slot) },
	}, nil
}

func (m *channelUserConcurrencyMiddleware) OnOutboundRawError(ctx context.Context, _ error) {
	m.releaseCurrent(ctx)
}

func (m *channelUserConcurrencyMiddleware) releaseCurrent(ctx context.Context) {
	if slot := m.current.Load(); slot != nil {
		m.releaseSlot(ctx, slot)
	}
}

func (m *channelUserConcurrencyMiddleware) releaseSlot(ctx context.Context, slot *userConcurrencySlot) {
	slot.once.Do(func() {
		slot.release()
		if channel := m.outbound.GetCurrentChannel(); channel != nil && log.DebugEnabled(ctx) {
			log.Debug(ctx, "channel per-user concurrency slot released",
				log.Int("channel_id", channel.ID),
				log.String("channel_name", channel.Name),
				log.Int("in_flight", m.manager.UserInFlight(channel.ID, slot.userKey)),
			)
		}
	})
}

type channelUserConcurrencyStream struct {
	streams.Stream[*llm.Response]

	release   func()
	closeOnce sync.Once
	closeErr  error
}

func (s *channelUserConcurrencyStream) Next() bool {
	if s.Stream.Next() {
		return true
	}
	_ = s.Close()
	return false
}

func (s *channelUserConcurrencyStream) Close() error {
	s.closeOnce.Do(func() {
		defer s.release()
		s.closeErr = s.Stream.Close()
	})
	return s.closeErr
}
