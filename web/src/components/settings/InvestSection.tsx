import { Settings } from "../../types"
import { DRIFT_PRESETS } from "./constants"
import TargetAllocationBar from "./TargetAllocationBar"

interface InvestSectionProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

export default function InvestSection({ draft, onChange }: InvestSectionProps) {
  return (
    <div className="space-y-6">
      <div>
        <label className="block text-sm font-medium text-[#1A1A1A] mb-2">再平衡漂移阈值</label>
        <p className="text-xs text-[#6C757D] mb-3">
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
            className="flex-1 h-2 bg-[#E9ECEF] rounded-lg appearance-none cursor-pointer accent-[#1A1A1A]"
          />
          <div className="flex items-center gap-1 w-20">
            <input
              type="number"
              min="1"
              max="30"
              value={draft.driftThreshold}
              onChange={(e) =>
                onChange({
                  driftThreshold: Math.max(1, Math.min(30, Number(e.target.value) || 1)),
                })
              }
              className="w-14 px-2 py-1.5 text-sm text-center border border-[#E9ECEF] rounded-lg focus:outline-none focus:ring-2 focus:ring-[#1A1A1A] focus:border-transparent"
            />
            <span className="text-xs text-[#6C757D]">%</span>
          </div>
        </div>
        <div className="flex flex-wrap gap-2 mt-3">
          {DRIFT_PRESETS.map((p) => (
            <button
              key={p}
              onClick={() => onChange({ driftThreshold: p })}
              className={`px-3 py-1 text-xs rounded-full border transition-colors ${
                draft.driftThreshold === p
                  ? "bg-[#1A1A1A] text-white border-[#1A1A1A]"
                  : "bg-white text-[#6C757D] border-[#E9ECEF] hover:border-[#ADB5BD]"
              }`}
            >
              {p}%
            </button>
          ))}
        </div>
      </div>

      <div>
        <label className="block text-sm font-medium text-[#1A1A1A] mb-2">目标配比</label>
        <p className="text-xs text-[#6C757D] mb-3">
          拖动分隔线调整各资产类别目标占比，用于再平衡建议和偏离提醒。
        </p>
        <TargetAllocationBar draft={draft} onChange={onChange} />
      </div>
    </div>
  )
}
