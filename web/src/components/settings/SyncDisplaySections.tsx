import { ArrowUp, ArrowDown } from "lucide-react"
import { Settings } from "../../types"
import { cn } from "../../utils"
import { DISPLAY_CURRENCIES, SYNC_PRESETS } from "./constants"

interface SectionProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

const pillClass = (active: boolean) =>
  cn(
    "rounded-full border px-3 py-1.5 text-xs font-medium transition-all",
    active
      ? "border-[#14161A] bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
      : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
  )

export function SyncSection({ draft, onChange }: SectionProps) {
  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">自动同步价格</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">定时从数据源获取最新价格。</p>
        <div className="flex flex-wrap gap-2">
          {SYNC_PRESETS.map((p) => (
            <button
              key={p.value}
              type="button"
              onClick={() => onChange({ syncInterval: p.value })}
              className={pillClass(draft.syncInterval === p.value)}
            >
              {p.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

export function DisplaySection({ draft, onChange }: SectionProps) {
  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">涨跌配色</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">选择盈亏颜色显示方式。</p>
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => onChange({ colorScheme: "green-up" })}
            className={cn(pillClass(draft.colorScheme === "green-up"), "flex items-center gap-1")}
          >
            <ArrowUp className="h-3.5 w-3.5 text-emerald-500" />
            <ArrowDown className="h-3.5 w-3.5 text-red-500" />
          </button>
          <button
            type="button"
            onClick={() => onChange({ colorScheme: "red-up" })}
            className={cn(pillClass(draft.colorScheme === "red-up"), "flex items-center gap-1")}
          >
            <ArrowUp className="h-3.5 w-3.5 text-red-500" />
            <ArrowDown className="h-3.5 w-3.5 text-emerald-500" />
          </button>
        </div>
      </div>
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">显示币种</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">
          所有资产将按此币种汇总显示，汇率自动转换。
        </p>
        <div className="flex flex-wrap gap-2">
          {DISPLAY_CURRENCIES.map((c) => (
            <button
              key={c.value}
              type="button"
              onClick={() => onChange({ displayCurrency: c.value })}
              className={pillClass(draft.displayCurrency === c.value)}
            >
              {c.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
