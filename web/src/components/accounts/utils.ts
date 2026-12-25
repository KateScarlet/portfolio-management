import type { AccountProvider } from "../../types"

export function formatSyncTime(ts?: string): string {
  if (!ts) return "尚未同步"
  const d = new Date(ts)
  if (Number.isNaN(d.getTime())) return "尚未同步"
  return d.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  })
}

export const DEFAULT_CREATE_CREDENTIAL_FIELDS: AccountProvider["credentialFields"] = [
  {
    key: "apiKey",
    label: "API Key",
    required: true,
    secret: false,
    placeholder: "输入 API Key",
  },
  {
    key: "apiSecret",
    label: "API Secret",
    required: true,
    secret: true,
    placeholder: "输入 API Secret",
  },
]

export const DEFAULT_EDIT_CREDENTIAL_FIELDS: AccountProvider["credentialFields"] = [
  {
    key: "apiKey",
    label: "API Key",
    required: false,
    secret: false,
    placeholder: "留空保持不变",
  },
  {
    key: "apiSecret",
    label: "API Secret",
    required: false,
    secret: true,
    placeholder: "留空保持不变",
  },
]
