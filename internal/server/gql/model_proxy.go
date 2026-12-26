// 职责: 将 GraphQL 代理枚举归一化为 HTTP 客户端支持的代理类型。
// 关联文件:
//   internal/server/gql/model.resolvers.go
//   internal/server/biz/model_fetcher.go
//   llm/httpclient/client.go
// 遵循的 Rules:
//   .agents/rules/go-general.md
// 注意事项:
//   不得修改调用方传入的代理配置；未知类型必须返回无效输入错误。

package gql

import (
	"fmt"
	"strings"

	"github.com/ldm2060/axonhub/internal/pkg/xerrors"
	"github.com/ldm2060/axonhub/llm/httpclient"
)

// normalizeFetchModelsProxy maps the GraphQL ProxyType enum onto the lowercase
// values the HTTP client understands. gqlgen preserves the caller's casing
// (and gqlparser validates enum values case-insensitively), while the HTTP
// client falls back to the environment proxy for unknown types.
func normalizeFetchModelsProxy(proxy *httpclient.ProxyConfig) (*httpclient.ProxyConfig, error) {
	if proxy == nil {
		return nil, nil
	}

	normalized := *proxy
	switch {
	case strings.EqualFold(strings.TrimSpace(string(proxy.Type)), string(httpclient.ProxyTypeDisabled)):
		normalized.Type = httpclient.ProxyTypeDisabled
	case strings.EqualFold(strings.TrimSpace(string(proxy.Type)), string(httpclient.ProxyTypeEnvironment)):
		normalized.Type = httpclient.ProxyTypeEnvironment
	case strings.EqualFold(strings.TrimSpace(string(proxy.Type)), string(httpclient.ProxyTypeURL)):
		normalized.Type = httpclient.ProxyTypeURL
	default:
		return nil, xerrors.NewCodedError(
			xerrors.ErrCodeInvalidInput,
			fmt.Sprintf("invalid proxy type %q: must be disabled, environment, or url", proxy.Type),
		)
	}

	return &normalized, nil
}
