import {
  Target,
  RefreshCw,
  Camera,
  Palette,
  Bell,
  Shield,
  Database,
  FileSpreadsheet,
} from "lucide-react"
import { AssetId, Settings, SnapshotFrequency } from "../../types"

export const DRIFT_PRESETS = [3, 5, 7, 10, 15, 20]

export const SYNC_PRESETS = [
  { value: 0, label: "关闭" },
  { value: 10, label: "10分钟" },
  { value: 30, label: "30分钟" },
  { value: 60, label: "1小时" },
  { value: 120, label: "2小时" },
  { value: 240, label: "4小时" },
]

export const SNAPSHOT_FREQUENCIES: { value: SnapshotFrequency; label: string }[] = [
  { value: "off", label: "关闭" },
  { value: "daily", label: "每日" },
  { value: "weekly", label: "每周" },
  { value: "monthly", label: "每月" },
]

export const SNAPSHOT_WEEKDAYS: { value: number; label: string }[] = [
  { value: 1, label: "周一" },
  { value: 2, label: "周二" },
  { value: 3, label: "周三" },
  { value: 4, label: "周四" },
  { value: 5, label: "周五" },
  { value: 6, label: "周六" },
  { value: 0, label: "周日" },
]

export const SNAPSHOT_TIME_PRESETS: { value: string; label: string }[] = [
  { value: "15:30", label: "15:30 A股收盘" },
  { value: "16:30", label: "16:30 港股收盘" },
  { value: "21:00", label: "21:00 晚间" },
  { value: "06:00", label: "06:00 美股收盘" },
]

export const SNAPSHOT_TIMEZONES: { value: string; label: string }[] = [
  { value: "Asia/Shanghai", label: "Asia/Shanghai (北京时间)" },
  { value: "Asia/Hong_Kong", label: "Asia/Hong_Kong (香港时间)" },
  { value: "Asia/Tokyo", label: "Asia/Tokyo (东京时间)" },
  { value: "America/New_York", label: "America/New_York (美东时间)" },
  { value: "Europe/London", label: "Europe/London (伦敦时间)" },
  { value: "UTC", label: "UTC (协调世界时)" },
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
  { id: "snapshot", label: "快照", icon: Camera },
  { id: "display", label: "显示", icon: Palette },
  { id: "notify", label: "通知", icon: Bell },
  { id: "portfolio-data", label: "导入导出", icon: FileSpreadsheet },
]

export const USER_SECTIONS = [
  { id: "sources", label: "行情源", icon: RefreshCw },
  { id: "security", label: "安全", icon: Shield },
  { id: "backup", label: "备份恢复", icon: Database },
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
