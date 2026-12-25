import { Settings } from "../../types"
import { cn } from "../../utils"
import { INPUT_COMPACT_CLASS } from "../ui/styles"
import { DRIFT_PRESETS } from "./constants"
import TargetAllocationBar from "./TargetAllocationBar"

interface InvestSectionProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

export default function InvestSection({ draft, onChange }: InvestSectionProps) {
  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">再平衡漂移阈值</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">
          当资产偏离目标配比超过此阈值时，提示需要再平衡。
        </p>
        <div className="flex items-center gap-3">
          <input
            type="range"
            min="1"
            max="30"
            step="1"
            value={draft.driftThreshold}
            onChange={(e) => onChange({ driftThreshold: Number(e.target.value) })}
            className="h-2 flex-1 cursor-pointer appearance-none rounded-lg bg-[#E6E9EF] accent-[#14161A]"
          />
          <div className="flex w-20 items-center gap-1.5">
            <input
              type="number"
              inputMode="numeric"
              min="1"
              max="30"
              value={draft.driftThreshold}
              onChange={(e) =>
                onChange({
                  driftThreshold: Math.max(1, Math.min(30, Number(e.target.value) || 1)),
                })
              }
              className={cn(INPUT_COMPACT_CLASS, "w-14 text-center font-mono")}
            />
            <span className="text-xs font-medium text-[#5A6272]">%</span>
          </div>
        </div>
        <div className="mt-3.5 flex flex-wrap gap-2">
          {DRIFT_PRESETS.map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => onChange({ driftThreshold: p })}
              className={cn(
                "rounded-full border px-3 py-1 font-mono text-xs font-medium transition-all",
                draft.driftThreshold === p
                  ? "border-[#14161A] bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
                  : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
              )}
            >
              {p}%
            </button>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <label className="block text-sm font-semibold text-[#14161A]">目标配比</label>
        <p className="mt-1 mb-3.5 text-xs text-[#767E8F]">
          拖动分隔线或直接输入各资产类别目标占比，用于再平衡建议和偏离提醒。
        </p>
        <TargetAllocationBar draft={draft} onChange={onChange} />
      </div>
    </div>
  )
}
