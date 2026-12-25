import { useState, useEffect, useRef, useCallback, useId } from "react"
import { ASSET_DEFINITIONS, Settings } from "../../types"
import { cn } from "../../utils"
import { INPUT_COMPACT_CLASS } from "../ui/styles"
import { ASSET_KEYS, ASSET_ORDER, MIN_SEG } from "./constants"

interface TargetAllocationBarProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

function clampPct(value: number): number {
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(100, Math.round(value)))
}

function getSegmentLabelMinPct(name: string): number {
  let units = 0
  for (const ch of name) {
    units += ch.charCodeAt(0) > 0x7f ? 2 : 1
  }
  return Math.ceil(units * 1.5 + 8)
}

export default function TargetAllocationBar({ draft, onChange }: TargetAllocationBarProps) {
  const idPrefix = useId()
  const barRef = useRef<HTMLDivElement>(null)
  const [dragIdx, setDragIdx] = useState<number | null>(null)
  const dragRef = useRef<{
    idx: number
    startX: number
    perPx: number
    pairTotal: number
    currentPcts: number[]
  } | null>(null)
  const currentPcts = ASSET_KEYS.map((k) => Number(draft[k]) || 0)
  const totalPct = currentPcts.reduce((sum, v) => sum + v, 0)

  const handlePointerDown = useCallback(
    (idx: number, e: React.PointerEvent) => {
      const bar = barRef.current
      if (!bar) return
      const w = bar.getBoundingClientRect().width
      if (w === 0) return

      const pairTotal = currentPcts[idx] + currentPcts[idx + 1]
      dragRef.current = {
        idx,
        startX: e.clientX,
        perPx: 100 / w,
        pairTotal,
        currentPcts: [...currentPcts],
      }
      setDragIdx(idx)
      ;(e.target as HTMLElement).setPointerCapture(e.pointerId)
    },
    [currentPcts]
  )

  useEffect(() => {
    if (dragIdx === null) return

    const onMove = (e: PointerEvent) => {
      const d = dragRef.current
      if (!d) return
      const delta = (e.clientX - d.startX) * d.perPx
      const lo = MIN_SEG
      const hi = Math.max(MIN_SEG, d.pairTotal - MIN_SEG)
      const newLeft = Math.round(Math.max(lo, Math.min(hi, d.currentPcts[d.idx] + delta)))
      const newRight = d.pairTotal - newLeft

      const patch: Record<string, number> = {}
      patch[ASSET_KEYS[d.idx]] = newLeft
      patch[ASSET_KEYS[d.idx + 1]] = newRight
      onChange(patch as Partial<Settings>)
    }

    const onUp = () => {
      dragRef.current = null
      setDragIdx(null)
    }

    window.addEventListener("pointermove", onMove)
    window.addEventListener("pointerup", onUp)
    return () => {
      window.removeEventListener("pointermove", onMove)
      window.removeEventListener("pointerup", onUp)
    }
  }, [dragIdx, onChange])

  const handleNormalize = () => {
    if (totalPct <= 0) return
    const scaled = currentPcts.map((v) => Math.max(0, Math.round((v / totalPct) * 100)))
    const sumScaled = scaled.reduce((s, v) => s + v, 0)
    const remainder = 100 - sumScaled
    if (remainder !== 0) {
      let maxIdx = 0
      for (let i = 1; i < scaled.length; i += 1) {
        if (scaled[i] > scaled[maxIdx]) maxIdx = i
      }
      scaled[maxIdx] = Math.max(0, scaled[maxIdx] + remainder)
    }
    const patch: Record<string, number> = {}
    ASSET_KEYS.forEach((key, i) => {
      patch[key] = scaled[i]
    })
    onChange(patch as Partial<Settings>)
  }

  const handleResetDefault = () => {
    const patch: Record<string, number> = {}
    ASSET_ORDER.forEach((id, i) => {
      patch[ASSET_KEYS[i]] = ASSET_DEFINITIONS[id].targetPct
    })
    onChange(patch as Partial<Settings>)
  }

  const barScale = totalPct > 100 ? 100 / totalPct : 1

  return (
    <div>
      <div
        ref={barRef}
        className="relative flex h-11 overflow-hidden rounded-xl bg-[#F1F3F6] select-none ring-1 ring-inset ring-black/5 sm:h-10"
      >
        {ASSET_ORDER.map((id, i) => {
          const def = ASSET_DEFINITIONS[id]
          const pct = currentPcts[i]
          const widthPct = Math.max(0, pct * barScale)
          const fullLabelMinPct = getSegmentLabelMinPct(def.name)
          return (
            <div
              key={id}
              title={`${def.name} ${pct}%`}
              className="relative flex items-center justify-center transition-[width] duration-75"
              style={{ width: `${widthPct}%`, backgroundColor: def.color }}
            >
              <div className="flex w-full items-center justify-center overflow-hidden px-1.5">
                {widthPct >= fullLabelMinPct ? (
                  <span
                    className={cn(
                      "truncate font-mono text-[11px] font-medium leading-none",
                      id === "cash" ? "text-[#4B5262]" : "text-white"
                    )}
                  >
                    {def.name} {pct}%
                  </span>
                ) : widthPct >= 8 ? (
                  <span
                    className={cn(
                      "truncate font-mono text-[11px] font-medium leading-none",
                      id === "cash" ? "text-[#4B5262]" : "text-white"
                    )}
                  >
                    {pct}%
                  </span>
                ) : null}
              </div>
              {i < ASSET_ORDER.length - 1 &&
                (() => {
                  const pairTotal = currentPcts[i] + currentPcts[i + 1]
                  const isConstrained = pairTotal <= MIN_SEG * 2
                  return (
                    <div
                      className={`absolute -right-3 top-0 bottom-0 z-10 flex w-6 cursor-col-resize items-center justify-center touch-none sm:-right-1.5 sm:w-3 ${
                        isConstrained ? "pointer-events-none opacity-0" : ""
                      }`}
                      onPointerDown={(e) => handlePointerDown(i, e)}
                    >
                      <div
                        className={`h-5 w-0.5 rounded-full transition-colors ${
                          dragIdx === i ? "bg-white" : "bg-white/55"
                        }`}
                      />
                    </div>
                  )
                })()}
            </div>
          )
        })}
      </div>

      <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
        {ASSET_ORDER.map((id, i) => {
          const def = ASSET_DEFINITIONS[id]
          const pct = currentPcts[i]
          const key = ASSET_KEYS[i]
          const inputId = `${idPrefix}-${id}`
          return (
            <div
              key={id}
              className="flex items-center justify-between gap-2 rounded-lg border border-[#EEF0F4] bg-white px-2.5 py-1.5"
            >
              <label
                htmlFor={inputId}
                className="flex min-w-0 flex-1 cursor-pointer items-center gap-2"
              >
                <span
                  className={cn(
                    "h-2.5 w-2.5 shrink-0 rounded-full",
                    id === "cash" && "border border-[#D5DAE3]"
                  )}
                  style={{ backgroundColor: def.color }}
                />
                <span className="truncate text-xs font-medium text-[#374151]" title={def.name}>
                  {def.name}
                </span>
              </label>
              <div className="flex shrink-0 items-center gap-1">
                <input
                  id={inputId}
                  type="number"
                  inputMode="numeric"
                  min="0"
                  max="100"
                  step="1"
                  aria-label={`${def.name}目标占比`}
                  value={pct}
                  onChange={(e) => {
                    const patch: Record<string, number> = {}
                    patch[key] = clampPct(Number(e.target.value))
                    onChange(patch as Partial<Settings>)
                  }}
                  className={cn(
                    INPUT_COMPACT_CLASS,
                    "h-7 w-14 px-1.5 text-center font-mono text-xs sm:text-xs"
                  )}
                />
                <span className="text-xs text-[#767E8F]">%</span>
              </div>
            </div>
          )
        })}
      </div>

      <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span
          className={cn(
            "font-mono font-medium",
            totalPct === 100 ? "text-emerald-700" : "text-amber-700"
          )}
        >
          合计 {totalPct}%{totalPct !== 100 ? "（建议为 100%）" : ""}
        </span>
        <div className="flex items-center gap-2">
          {totalPct === 0 && (
            <button
              type="button"
              onClick={handleResetDefault}
              className="rounded-lg border border-[#DCE0E8] bg-white px-2.5 py-1 text-[11px] font-medium text-[#4B5262] transition-colors hover:border-[#BFC6D2] hover:text-[#14161A]"
            >
              恢复默认
            </button>
          )}
          {totalPct > 0 && totalPct !== 100 && (
            <button
              type="button"
              onClick={handleNormalize}
              className="rounded-lg border border-amber-300/80 bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-800 transition-colors hover:bg-amber-100"
            >
              归一化为 100%
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
