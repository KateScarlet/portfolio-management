import { format } from "date-fns"
import { AlertCircle, Clock } from "lucide-react"
import { Settings, SnapshotStatus } from "../../types"
import { cn } from "../../utils"
import { INPUT_CLASS, LABEL_CLASS } from "../ui/styles"
import {
  SNAPSHOT_FREQUENCIES,
  SNAPSHOT_TIME_PRESETS,
  SNAPSHOT_TIMEZONES,
  SNAPSHOT_WEEKDAYS,
} from "./constants"

interface SnapshotSectionProps {
  draft: Settings
  savedSettings: Settings
  onChange: (patch: Partial<Settings>) => void
  status: SnapshotStatus | null
}

const pillClass = (active: boolean) =>
  cn(
    "rounded-full border px-3 py-1.5 text-xs font-medium transition-all",
    active
      ? "border-[#14161A] bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
      : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
  )

const DAY_OF_MONTH_OPTIONS = Array.from({ length: 30 }, (_, i) => ({
  value: i + 1,
  label: `${i + 1} 日`,
})).concat([{ value: 31, label: "月末（自动适配当月最后一天）" }])

function hasSnapshotChanges(draft: Settings, saved: Settings): boolean {
  return (
    draft.snapshotFrequency !== saved.snapshotFrequency ||
    draft.snapshotTime !== saved.snapshotTime ||
    draft.snapshotWeekday !== saved.snapshotWeekday ||
    draft.snapshotDayOfMonth !== saved.snapshotDayOfMonth ||
    draft.snapshotTimezone !== saved.snapshotTimezone ||
    draft.snapshotSyncBefore !== saved.snapshotSyncBefore
  )
}

function formatStatusTime(iso?: string): string {
  if (!iso) return "-"
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "-"
  return format(d, "yyyy-MM-dd HH:mm")
}

export default function SnapshotSection({
  draft,
  savedSettings,
  onChange,
  status,
}: SnapshotSectionProps) {
  const isDirty = hasSnapshotChanges(draft, savedSettings)
  const timezoneOptions = SNAPSHOT_TIMEZONES.some((tz) => tz.value === draft.snapshotTimezone)
    ? SNAPSHOT_TIMEZONES
    : [{ value: draft.snapshotTimezone, label: draft.snapshotTimezone }, ...SNAPSHOT_TIMEZONES]

  const statusLabel = status?.running ? "执行中" : status?.enabled ? "已启用" : "未启用"

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">定时自动快照</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">
          按设定周期自动记录组合资产快照，持续完善历史净值曲线与收益指标。
        </p>
        <div className="flex flex-wrap gap-2">
          {SNAPSHOT_FREQUENCIES.map((freq) => (
            <button
              key={freq.value}
              type="button"
              onClick={() => onChange({ snapshotFrequency: freq.value })}
              className={pillClass(draft.snapshotFrequency === freq.value)}
            >
              {freq.label}
            </button>
          ))}
        </div>
      </div>

      {draft.snapshotFrequency !== "off" && (
        <>
          {draft.snapshotFrequency === "weekly" && (
            <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
              <label className="block text-sm font-semibold text-[#14161A]">执行星期</label>
              <p className="mt-1 mb-3 text-xs text-[#767E8F]">选择每周执行自动快照的日期。</p>
              <div className="flex flex-wrap gap-2">
                {SNAPSHOT_WEEKDAYS.map((day) => (
                  <button
                    key={day.value}
                    type="button"
                    onClick={() => onChange({ snapshotWeekday: day.value })}
                    className={pillClass(draft.snapshotWeekday === day.value)}
                  >
                    {day.label}
                  </button>
                ))}
              </div>
            </div>
          )}

          {draft.snapshotFrequency === "monthly" && (
            <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
              <label
                htmlFor="snapshot-day-of-month"
                className="block text-sm font-semibold text-[#14161A]"
              >
                执行日期
              </label>
              <p className="mt-1 mb-3 text-xs text-[#767E8F]">
                选择每月执行自动快照的日期，若当月不足该天数将自动提前至当月最后一天。
              </p>
              <select
                id="snapshot-day-of-month"
                value={draft.snapshotDayOfMonth}
                onChange={(e) => onChange({ snapshotDayOfMonth: Number(e.target.value) })}
                className={INPUT_CLASS}
              >
                {DAY_OF_MONTH_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>
          )}

          <div className="space-y-3 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label htmlFor="snapshot-time" className={cn(LABEL_CLASS, "mb-1.5")}>
                  执行时间
                </label>
                <input
                  id="snapshot-time"
                  type="time"
                  value={draft.snapshotTime}
                  onChange={(e) => onChange({ snapshotTime: e.target.value })}
                  className={cn(INPUT_CLASS, "font-mono")}
                />
              </div>
              <div>
                <label htmlFor="snapshot-timezone" className={cn(LABEL_CLASS, "mb-1.5")}>
                  时区
                </label>
                <select
                  id="snapshot-timezone"
                  value={draft.snapshotTimezone}
                  onChange={(e) => onChange({ snapshotTimezone: e.target.value })}
                  className={INPUT_CLASS}
                >
                  {timezoneOptions.map((tz) => (
                    <option key={tz.value} value={tz.value}>
                      {tz.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div>
              <p className="mb-2 text-[11px] font-medium text-[#767E8F]">常用市场收盘预设</p>
              <div className="flex flex-wrap gap-2">
                {SNAPSHOT_TIME_PRESETS.map((preset) => (
                  <button
                    key={preset.value}
                    type="button"
                    onClick={() => onChange({ snapshotTime: preset.value })}
                    className={pillClass(draft.snapshotTime === preset.value)}
                  >
                    {preset.label}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="flex items-center justify-between gap-4 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
            <div className="min-w-0">
              <p className="text-sm font-semibold text-[#14161A]">快照前自动同步行情</p>
              <p className="mt-1 text-xs text-[#767E8F]">
                在执行快照前先尝试拉取最新价格，确保记录反映最新收盘估值。
              </p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={draft.snapshotSyncBefore}
              aria-label="快照前自动同步行情"
              onClick={() => onChange({ snapshotSyncBefore: !draft.snapshotSyncBefore })}
              className={cn(
                "relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors",
                draft.snapshotSyncBefore ? "bg-[#14161A]" : "bg-[#DCE0E8]"
              )}
            >
              <span
                className={cn(
                  "inline-block h-4 w-4 transform rounded-full bg-white shadow-xs transition-transform",
                  draft.snapshotSyncBefore ? "translate-x-6" : "translate-x-1"
                )}
              />
            </button>
          </div>
        </>
      )}

      <div className="rounded-xl border border-[#EEF0F4] bg-white p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-sm font-semibold text-[#14161A]">
            <Clock className="h-4 w-4 text-[#5A6272]" />
            <span>调度状态</span>
          </div>
          <span
            className={cn(
              "inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium",
              status?.running
                ? "bg-sky-50 text-sky-700 ring-1 ring-inset ring-sky-600/15"
                : status?.enabled
                  ? "bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-600/15"
                  : "bg-[#F1F3F6] text-[#5A6272]"
            )}
          >
            {statusLabel}
          </span>
        </div>

        <div className="mt-3 grid grid-cols-1 gap-2.5 text-xs sm:grid-cols-2">
          <div className="rounded-lg bg-[#FAFBFD] px-3 py-2">
            <p className="text-[#767E8F]">下次执行时间</p>
            <p className="mt-0.5 font-mono font-medium text-[#14161A]">
              {status?.enabled ? formatStatusTime(status.nextRunAt) : "-"}
            </p>
          </div>
          <div className="rounded-lg bg-[#FAFBFD] px-3 py-2">
            <p className="text-[#767E8F]">上次自动快照</p>
            <p className="mt-0.5 font-mono font-medium text-[#14161A]">
              {formatStatusTime(status?.lastRunAt)}
            </p>
          </div>
        </div>

        {status?.lastError && (
          <div className="mt-3 flex items-start gap-2 rounded-lg border border-red-200/70 bg-red-50 px-3 py-2 text-xs text-red-700">
            <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            <span className="break-words">最近异常：{status.lastError}</span>
          </div>
        )}

        {isDirty && (
          <p className="mt-3 text-xs font-medium text-amber-700">
            保存设置后生效，当前显示的是已保存的调度状态。
          </p>
        )}
      </div>
    </div>
  )
}
