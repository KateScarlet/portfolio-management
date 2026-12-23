import { Target, RefreshCw, Palette, Bell, Shield } from "lucide-react"
import { AssetId, Settings } from "../../types"

export const DRIFT_PRESETS = [3, 5, 7, 10, 15, 20]

export const SYNC_PRESETS = [
  { value: 0, label: "关闭" },
  { value: 10, label: "10分钟" },
  { value: 30, label: "30分钟" },
  { value: 60, label: "1小时" },
  { value: 120, label: "2小时" },
  { value: 240, label: "4小时" },
]

export const SUMMARY_INTERVALS = [
  { value: "off", label: "关闭" },
  { value: "daily", label: "每日" },
  { value: "weekly", label: "每周" },
]

export const DISPLAY_CURRENCIES = [
  { value: "CNY", label: "CNY ¥" },
  { value: "USD", label: "USD $" },
  { value: "HKD", label: "HKD $" },
  { value: "EUR", label: "EUR €" },
  { value: "JPY", label: "JPY ¥" },
  { value: "GBP", label: "GBP £" },
]

export const PORTFOLIO_SECTIONS = [
  { id: "invest", label: "投资", icon: Target },
  { id: "sync", label: "同步", icon: RefreshCw },
  { id: "display", label: "显示", icon: Palette },
  { id: "notify", label: "通知", icon: Bell },
]

export const USER_SECTIONS = [
  { id: "sources", label: "行情源", icon: RefreshCw },
  { id: "security", label: "安全", icon: Shield },
]

export const SYSTEM_SECTIONS = [{ id: "system-security", label: "认证", icon: Shield }]

export type SettingsScope = "portfolio" | "user" | "system"

export interface WebAuthnDraft {
  enabled: boolean
  rpid: string
  rpOrigins: string
}

export interface NotifyTestResult {
  success: boolean
  message: string
}

export const ASSET_ORDER: AssetId[] = ["stocks", "bonds", "cash", "commodities"]
export const ASSET_KEYS = ASSET_ORDER.map(
  (id) => `target${id.charAt(0).toUpperCase() + id.slice(1)}` as keyof Settings
)
export const MIN_SEG = 0
