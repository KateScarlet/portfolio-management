import { ArrowUp, ArrowDown } from "lucide-react"
import { Settings } from "../../types"
import { DISPLAY_CURRENCIES, SYNC_PRESETS } from "./constants"

interface SectionProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

export function SyncSection({ draft, onChange }: SectionProps) {
  return (
    <div className="space-y-6">
      <div>
        <label className="block text-sm font-medium text-[#1A1A1A] mb-2">自动同步价格</label>
        <p className="text-xs text-[#6C757D] mb-3">定时从数据源获取最新价格。</p>
        <div className="flex flex-wrap gap-2">
          {SYNC_PRESETS.map((p) => (
            <button
              key={p.value}
              onClick={() => onChange({ syncInterval: p.value })}
              className={`px-3 py-1 text-xs rounded-full border transition-colors ${
                draft.syncInterval === p.value
                  ? "bg-[#1A1A1A] text-white border-[#1A1A1A]"
                  : "bg-white text-[#6C757D] border-[#E9ECEF] hover:border-[#ADB5BD]"
              }`}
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
    <div className="space-y-6">
      <div>
        <label className="block text-sm font-medium text-[#1A1A1A] mb-2">涨跌配色</label>
        <p className="text-xs text-[#6C757D] mb-3">选择盈亏颜色显示方式。</p>
        <div className="flex flex-wrap gap-2">
          <button
            onClick={() => onChange({ colorScheme: "green-up" })}
            className={`flex items-center gap-1 px-3 py-1 text-xs rounded-full border transition-colors ${
              draft.colorScheme === "green-up"
                ? "bg-[#1A1A1A] text-white border-[#1A1A1A]"
                : "bg-white text-[#6C757D] border-[#E9ECEF] hover:border-[#ADB5BD]"
            }`}
          >
            <ArrowUp className="w-3 h-3 text-emerald-600" />
            <ArrowDown className="w-3 h-3 text-orange-600" />
          </button>
          <button
            onClick={() => onChange({ colorScheme: "red-up" })}
            className={`flex items-center gap-1 px-3 py-1 text-xs rounded-full border transition-colors ${
              draft.colorScheme === "red-up"
                ? "bg-[#1A1A1A] text-white border-[#1A1A1A]"
                : "bg-white text-[#6C757D] border-[#E9ECEF] hover:border-[#ADB5BD]"
            }`}
          >
            <ArrowUp className="w-3 h-3 text-red-600" />
            <ArrowDown className="w-3 h-3 text-emerald-600" />
          </button>
        </div>
      </div>
      <div>
        <label className="block text-sm font-medium text-[#1A1A1A] mb-2">显示币种</label>
        <p className="text-xs text-[#6C757D] mb-3">所有资产将按此币种汇总显示，汇率自动转换。</p>
        <div className="flex flex-wrap gap-2">
          {DISPLAY_CURRENCIES.map((c) => (
            <button
              key={c.value}
              onClick={() => onChange({ displayCurrency: c.value })}
              className={`px-3 py-1 text-xs rounded-full border transition-colors ${
                draft.displayCurrency === c.value
                  ? "bg-[#1A1A1A] text-white border-[#1A1A1A]"
                  : "bg-white text-[#6C757D] border-[#E9ECEF] hover:border-[#ADB5BD]"
              }`}
            >
              {c.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
