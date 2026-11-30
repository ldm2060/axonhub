// 职责: 锁定 ChannelSettingsInput 的 realtime 字段绑定，避免 settings 相关 mutation 因输入解析器缺失而 panic。
// 关联文件:
//
//	internal/server/gql/gqlgen.yml
//	internal/server/gql/axonhub.graphql
//	internal/objects/channel_realtime.go
//	internal/server/biz/channel_settings.go
//
// 遵循的 Rules:
//
//	.agents/rules/ent-graphql.md
//
// 注意事项:
//
//	settings 里出现 realtime 键（即使值是 null）就会走到该字段的输入解析路径；
//	绑定缺失时 gqlgen 生成的是 panic 桩，客户端只能看到 "internal system error"。
//	前端编辑渠道时 updateChannel/updateChannelSettings 总会带上 settings，所以这不是可选路径。

package gql

import (
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"

	"github.com/ldm2060/axonhub/internal/objects"
)

func TestUnmarshalInputChannelSettingsInput_Realtime(t *testing.T) {
	tests := []struct {
		name    string
		input   map[string]any
		want    *objects.ChannelRealtimeConfig
		wantNil bool
	}{
		{
			name:    "missing field leaves the setting unset",
			input:   map[string]any{},
			wantNil: true,
		},
		{
			// The channel edit dialog always sends a settings patch, so an
			// explicit null is the common clear-the-config case.
			name:    "explicit null clears the setting",
			input:   map[string]any{"realtime": nil},
			wantNil: true,
		},
		{
			name: "full config binds to the model type",
			input: map[string]any{
				"realtime": map[string]any{
					"enabled":               true,
					"protocol":              "openai/realtime-ws",
					"baseURL":               "wss://api.openai.com",
					"path":                  "/v1/realtime",
					"handshakeTimeoutMs":    3456,
					"clientEventsPerSecond": 1024,
				},
			},
			want: &objects.ChannelRealtimeConfig{
				Enabled:               true,
				Protocol:              "openai/realtime-ws",
				BaseURL:               "wss://api.openai.com",
				Path:                  "/v1/realtime",
				HandshakeTimeoutMs:    lo.ToPtr(int64(3456)),
				ClientEventsPerSecond: lo.ToPtr(int64(1024)),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, err := (&executionContext{}).unmarshalInputChannelSettingsInput(t.Context(), tt.input)
			require.NoError(t, err)

			if tt.wantNil {
				require.Nil(t, input.Realtime)
				return
			}

			require.Equal(t, tt.want, input.Realtime)
		})
	}
}

func TestUnmarshalInputUpdateChannelSettingsInput_Realtime(t *testing.T) {
	input, err := (&executionContext{}).unmarshalInputUpdateChannelSettingsInput(t.Context(), map[string]any{
		"realtime": map[string]any{
			"enabled":            true,
			"protocol":           "qwen/realtime-ws",
			"baseURL":            "wss://dashscope.aliyuncs.com",
			"path":               "/api-ws/v1/realtime",
			"handshakeTimeoutMs": 1234,
		},
	})
	require.NoError(t, err)
	require.Equal(t, &objects.ChannelRealtimeConfig{
		Enabled:            true,
		Protocol:           "qwen/realtime-ws",
		BaseURL:            "wss://dashscope.aliyuncs.com",
		Path:               "/api-ws/v1/realtime",
		HandshakeTimeoutMs: lo.ToPtr(int64(1234)),
	}, input.Realtime)

	cleared, err := (&executionContext{}).unmarshalInputUpdateChannelSettingsInput(t.Context(), map[string]any{"realtime": nil})
	require.NoError(t, err)
	require.Nil(t, cleared.Realtime)
}

// The channel edit dialog commits the auto-disable configuration through
// updateChannel together with the channel's settings, so the settings input
// must unmarshal without panicking for that payload to reach the service.
func TestUpdateChannelAcceptsSettingsWithAutoDisableConfig(t *testing.T) {
	db, seed, execute := realtimeConfigGraphQLFixture(t)
	input := map[string]any{
		"type":              "openai",
		"name":              "auto-disable-channel",
		"credentials":       map[string]any{"apiKey": "synthetic"},
		"supportedModels":   []string{"gpt-4o-mini"},
		"defaultTestModel":  "gpt-4o-mini",
		"autoDisableConfig": map[string]any{"mode": "INHERIT_GLOBAL"},
	}
	status, body := execute(`mutation($i:CreateChannelInput!){createChannel(input:$i){id}}`, map[string]any{"i": input})
	require.Equal(t, 200, status, string(body))
	require.False(t, gjson.GetBytes(body, "errors").Exists(), string(body))
	id := gjson.GetBytes(body, "data.createChannel.id").String()
	require.NotEmpty(t, id, string(body))

	patches := []map[string]any{
		{"settings": map[string]any{"realtime": nil}},
		{"settings": map[string]any{"realtime": map[string]any{
			"enabled":  true,
			"protocol": "openai/realtime-ws",
			"baseURL":  "wss://api.openai.com",
			"path":     "/v1/realtime",
		}}},
		{
			"autoDisableConfig": map[string]any{"mode": "CUSTOM", "enabled": true, "statuses": []any{map[string]any{"status": 401, "times": 3}}},
			"policies":          map[string]any{"stream": "unlimited", "apiKeyAutoDisableMode": "custom", "apiKeyAutoDisableRules": []any{map[string]any{"statusCodes": []int{401}, "times": 3, "action": "permanent_disable"}}},
		},
	}

	for _, patch := range patches {
		status, body = execute(`mutation($id:ID!,$i:UpdateChannelInput!){updateChannel(id:$id,input:$i){id}}`, map[string]any{"id": id, "i": patch})
		require.Equal(t, 200, status, string(body))
		require.NotContains(t, string(body), "internal system error", string(body))
		require.False(t, gjson.GetBytes(body, "errors").Exists(), string(body))
	}

	stored := db.Channel.Query().OnlyX(seed)
	require.NotNil(t, stored.Settings.Realtime)
	require.Equal(t, "openai/realtime-ws", stored.Settings.Realtime.Protocol)
	require.Equal(t, objects.AutoDisableMode("CUSTOM"), stored.AutoDisableConfig.Mode)
	require.Equal(t, objects.APIKeyAutoDisableModeCustom, stored.Policies.APIKeyAutoDisableMode)
}

func TestUpdateChannelSettingsAcceptsRealtimePatch(t *testing.T) {
	db, seed, execute := realtimeConfigGraphQLFixture(t)
	input := map[string]any{
		"type":             "openai",
		"name":             "settings-patch-channel",
		"credentials":      map[string]any{"apiKey": "synthetic"},
		"supportedModels":  []string{"gpt-4o-mini"},
		"defaultTestModel": "gpt-4o-mini",
	}
	status, body := execute(`mutation($i:CreateChannelInput!){createChannel(input:$i){id}}`, map[string]any{"i": input})
	require.Equal(t, 200, status, string(body))
	id := gjson.GetBytes(body, "data.createChannel.id").String()
	require.NotEmpty(t, id, string(body))

	for _, realtime := range []any{
		nil,
		map[string]any{
			"enabled":  true,
			"protocol": "openai/realtime-ws",
			"baseURL":  "wss://api.openai.com",
			"path":     "/v1/realtime",
		},
	} {
		status, body = execute(
			`mutation($id:ID!,$i:UpdateChannelSettingsInput!){updateChannelSettings(id:$id,input:$i){id}}`,
			map[string]any{"id": id, "i": map[string]any{"realtime": realtime}},
		)
		require.Equal(t, 200, status, string(body))
		require.NotContains(t, string(body), "internal system error", string(body))
		require.False(t, gjson.GetBytes(body, "errors").Exists(), string(body))
	}

	require.NotNil(t, db.Channel.Query().OnlyX(seed).Settings.Realtime)
}
