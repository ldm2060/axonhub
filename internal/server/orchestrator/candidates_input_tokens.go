// 职责: 按渠道的最小/最大输入 Token 设置，过滤掉估算提示 Token 数不在范围内的候选渠道。
// 关联文件:
//
//	internal/objects/channel.go
//	internal/server/orchestrator/select_candidates.go
//	internal/server/orchestrator/candidates_condition.go
//
// 遵循的 Rules:
//
//	.agents/rules/go-general.md
//
// 注意事项:
//
//	Token 数按字符估算，不是上游的实际分词结果；阈值只用于路由筛选，不保证精确。
//	最大输入 Token 数小于 1 视为未设置。
package orchestrator

import (
	"context"

	"github.com/samber/lo"

	"github.com/ldm2060/axonhub/internal/log"
	"github.com/ldm2060/axonhub/internal/objects"
	"github.com/ldm2060/axonhub/llm"
)

// InputTokensSelector filters out channels whose MinInputTokens or MaxInputTokens
// setting excludes the estimated prompt token count of the request.
type InputTokensSelector struct {
	wrapped CandidateSelector
}

func WithInputTokensSelector(wrapped CandidateSelector) *InputTokensSelector {
	return &InputTokensSelector{wrapped: wrapped}
}

func (s *InputTokensSelector) Select(ctx context.Context, req *llm.Request) ([]*ChannelModelsCandidate, error) {
	candidates, err := s.wrapped.Select(ctx, req)
	if err != nil {
		return nil, err
	}

	if len(candidates) == 0 {
		return candidates, nil
	}

	promptTokens := estimatePromptTokens(req)

	filtered := lo.Filter(candidates, func(c *ChannelModelsCandidate, _ int) bool {
		if c.Channel == nil || c.Channel.Settings == nil {
			return true
		}
		return withinInputTokenBounds(c.Channel.Settings, promptTokens)
	})

	if log.DebugEnabled(ctx) {
		log.Debug(ctx, "InputTokensSelector: filtered candidates",
			log.Int64("estimated_prompt_tokens", promptTokens),
			log.Int("before", len(candidates)),
			log.Int("after", len(filtered)),
		)
	}

	return filtered, nil
}

// withinInputTokenBounds reports whether a request with the given estimated prompt
// token count may use a channel. Both bounds are inclusive.
func withinInputTokenBounds(settings *objects.ChannelSettings, promptTokens int64) bool {
	if settings.MinInputTokens != nil && promptTokens < int64(*settings.MinInputTokens) {
		return false
	}

	if settings.MaxInputTokens != nil && *settings.MaxInputTokens > 0 && promptTokens > int64(*settings.MaxInputTokens) {
		return false
	}

	return true
}
