// 职责: 为渠道模型同步构建表单代理配置，并避免编辑对话框回放过期快照。
// 关联文件:
//   frontend/src/features/channels/components/channels-action-dialog.tsx
//   frontend/src/features/channels/components/channels-proxy-dialog.tsx
//   frontend/src/features/channels/data/schema.ts
// 遵循的 Rules:
//   .agents/rules/frontend-general.md
// 注意事项:
//   编辑对话框必须省略代理覆盖，让后端读取最新保存的渠道代理。
import type { ProxyType } from '../data/schema';

export type FetchModelsProxyType = 'disabled' | 'environment' | 'url';

export interface FetchModelsFormProxy {
  url?: string;
  username?: string;
  password?: string;
}

export interface FetchModelsProxyPayload extends FetchModelsFormProxy {
  type: FetchModelsProxyType;
}

// The create/duplicate dialog renders proxy controls, so the current form
// values are what the user selected. The edit dialog has no proxy editor: it
// must omit the override so the backend resolves the latest saved channel
// proxy instead of replaying the snapshot captured when the dialog opened.
export function buildFetchModelsProxy(params: {
  isEdit: boolean;
  proxyType: ProxyType;
  proxyConfig?: FetchModelsFormProxy;
}): FetchModelsProxyPayload | undefined {
  if (params.isEdit) {
    return undefined;
  }

  return {
    ...(params.proxyConfig ?? {}),
    type: params.proxyType as FetchModelsProxyType,
  };
}
