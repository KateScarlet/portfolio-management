import { useState, useEffect, useRef, useCallback } from "react"
import { ASSET_DEFINITIONS, Settings } from "../../types"
import { ASSET_KEYS, ASSET_ORDER, MIN_SEG } from "./constants"

interface TargetAllocationBarProps {
  draft: Settings
  onChange: (patch: Partial<Settings>) => void
}

export default function TargetAllocationBar({ draft, onChange }: TargetAllocationBarProps) {
  const barRef = useRef<HTMLDivElement>(null)
  const [dragIdx, setDragIdx] = useState<number | null>(null)
  const dragRef = useRef<{
    idx: number
    startX: number
    perPx: number
    belowSum: number
    aboveSum: number
    currentPcts: number[]
  } | null>(null)
  const currentPcts = ASSET_KEYS.map((k) => draft[k] as number)

  const handlePointerDown = useCallback(
    (idx: number, e: React.PointerEvent) => {
      const bar = barRef.current
      if (!bar) return
      const w = bar.getBoundingClientRect().width
      if (w === 0) return

      const pcts = currentPcts
      const belowSum = pcts.slice(0, idx).reduce((s, v) => s + v, 0)
      const aboveSum = pcts.slice(idx + 2).reduce((s, v) => s + v, 0)

      dragRef.current = {
        idx,
        startX: e.clientX,
        perPx: 100 / w,
        belowSum,
        aboveSum,
        currentPcts: [...pcts],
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
      const hi = 100 - d.belowSum - d.aboveSum - MIN_SEG
      const newLeft = Math.round(Math.max(lo, Math.min(hi, d.currentPcts[d.idx] + delta)))
      const newRight = 100 - d.belowSum - d.aboveSum - newLeft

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

  return (
    <div>
      <div
        ref={barRef}
        className="relative flex h-11 overflow-hidden rounded-xl select-none ring-1 ring-inset ring-black/5 sm:h-10"
      >
        {ASSET_ORDER.map((id, i) => {
          const def = ASSET_DEFINITIONS[id]
          const pct = currentPcts[i]
          return (
            <div
              key={id}
              className="relative flex items-center justify-center transition-[width] duration-75"
              style={{ width: `${pct}%`, backgroundColor: def.color }}
            >
              {pct >= 10 && (
                <span
                  className={`font-mono text-[11px] font-medium leading-none whitespace-nowrap ${id === "cash" ? "text-[#4B5262]" : "text-white"}`}
                >
                  {def.name} {pct}%
                </span>
              )}
              {i < 3 &&
                (() => {
                  const belowSum = currentPcts.slice(0, i).reduce((s, v) => s + v, 0)
                  const aboveSum = currentPcts.slice(i + 2).reduce((s, v) => s + v, 0)
                  const isConstrained = belowSum + aboveSum >= 100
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
      <div className="mt-2.5 flex flex-wrap items-center gap-4">
        {ASSET_ORDER.map((id, i) => {
          const def = ASSET_DEFINITIONS[id]
          const pct = currentPcts[i]
          return (
            <div key={id} className="flex items-center gap-1.5">
              <div
                className={`h-2 w-2 shrink-0 rounded-full ${id === "cash" ? "border border-[#D5DAE3]" : ""}`}
                style={{ backgroundColor: def.color }}
              />
              <span className="text-[11px] text-[#5A6272]">
                {def.name}
                {pct < 10 ? ` ${pct}%` : ""}
              </span>
            </div>
          )
        })}
      </div>
    </div>
  )
}
