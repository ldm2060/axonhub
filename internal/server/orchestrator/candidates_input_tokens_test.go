// 职责: 验证按最小/最大输入 Token 设置过滤候选渠道时的边界与未设置行为。
// 关联文件:
//
//	internal/server/orchestrator/candidates_input_tokens.go
//
// 遵循的 Rules:
//
//	.agents/rules/go-general.md
package orchestrator

import (
	"context"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/require"

	"github.com/ldm2060/axonhub/internal/ent"
	"github.com/ldm2060/axonhub/internal/objects"
	"github.com/ldm2060/axonhub/internal/server/biz"
	"github.com/ldm2060/axonhub/llm"
)

type staticInputTokensCandidateSelector []*ChannelModelsCandidate

func (s staticInputTokensCandidateSelector) Select(context.Context, *llm.Request) ([]*ChannelModelsCandidate, error) {
	return s, nil
}

type errorCandidateSelector struct {
	err error
}

func (s errorCandidateSelector) Select(context.Context, *llm.Request) ([]*ChannelModelsCandidate, error) {
	return nil, s.err
}

func TestInputTokensSelector_Select(t *testing.T) {
	req := &llm.Request{
		Messages: []llm.Message{
			{Role: "user", Content: llm.MessageContent{Content: lo.ToPtr(strings.Repeat("a", 400))}},
		},
	}
	promptTokens := estimatePromptTokens(req)
	require.Positive(t, promptTokens)

	newCandidate := func(name string, settings *objects.ChannelSettings) *ChannelModelsCandidate {
		return &ChannelModelsCandidate{
			Channel: &biz.Channel{Channel: &ent.Channel{Name: name, Settings: settings}},
		}
	}

	tests := []struct {
		name     string
		min      *int
		max      *int
		wantKept bool
	}{
		{name: "no bounds", wantKept: true},
		{name: "min equal to prompt is inclusive", min: lo.ToPtr(int(promptTokens)), wantKept: true},
		{name: "min above prompt is filtered", min: lo.ToPtr(int(promptTokens) + 1), wantKept: false},
		{name: "max equal to prompt is inclusive", max: lo.ToPtr(int(promptTokens)), wantKept: true},
		{name: "max below prompt is filtered", max: lo.ToPtr(int(promptTokens) - 1), wantKept: false},
		{name: "bounds around prompt", min: lo.ToPtr(int(promptTokens) - 1), max: lo.ToPtr(int(promptTokens) + 1), wantKept: true},
		{name: "zero max means no maximum", max: lo.ToPtr(0), wantKept: true},
		{name: "negative max means no maximum", max: lo.ToPtr(-1), wantKept: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bounded := newCandidate("bounded", &objects.ChannelSettings{MinInputTokens: tt.min, MaxInputTokens: tt.max})
			unbounded := newCandidate("unbounded", &objects.ChannelSettings{})
			withoutSettings := newCandidate("without-settings", nil)
			withoutChannel := &ChannelModelsCandidate{}

			want := []*ChannelModelsCandidate{unbounded, withoutSettings, withoutChannel}
			if tt.wantKept {
				want = append([]*ChannelModelsCandidate{bounded}, want...)
			}

			got, err := WithInputTokensSelector(staticInputTokensCandidateSelector{
				bounded, unbounded, withoutSettings, withoutChannel,
			}).Select(context.Background(), req)
			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}

func TestInputTokensSelector_Select_WrapsErrors(t *testing.T) {
	selector := WithInputTokensSelector(errorCandidateSelector{err: context.DeadlineExceeded})

	_, err := selector.Select(context.Background(), &llm.Request{})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
