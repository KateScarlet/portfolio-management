import React from "react"
import { CheckCircle2 } from "lucide-react"
import { AssetId, ASSET_DEFINITIONS, ColorScheme } from "../types"
import AssetIcon from "./AssetIcon"
import { cn, formatCurrencyByCode, getProfitColor, toDecimal } from "../utils"
import { CARD_CLASS, CARD_HEADER_CLASS, SECTION_TITLE_CLASS } from "./ui/styles"

interface RebalancePanelProps {
  assets: Record<AssetId, string>
  total: string
  driftThreshold: number
  colorScheme: ColorScheme
  targetPcts: Record<AssetId, number>
  displayCurrency: string
}

export default function RebalancePanel({
  assets,
  total,
  driftThreshold,
  colorScheme,
  targetPcts,
  displayCurrency,
}: RebalancePanelProps) {
  if (toDecimal(total).isZero()) {
    return null
  }

  const items = Object.keys(ASSET_DEFINITIONS).map((key) => {
    const id = key as AssetId
    const def = ASSET_DEFINITIONS[id]
    const targetPct = targetPcts[id]
    const currentValue = assets[id] || "0"
    const currentPct = toDecimal(total).gt(0) ? toDecimal(currentValue).div(total).toNumber() : 0
    const targetValue = toDecimal(total).times(targetPct).div(100).toString()
    const difference = toDecimal(targetValue).minus(currentValue).toString()
    const driftPct = currentPct * 100 - targetPct
    const isBalanced = Math.abs(driftPct) < driftThreshold

    return {
      id,
      def,
      targetPct,
      currentPct,
      currentValue,
      targetValue,
      difference,
      driftPct,
      isBalanced,
      action: !isBalanced
        ? toDecimal(difference).gt(0)
          ? "buy"
          : toDecimal(difference).lt(0)
            ? "sell"
            : "keep"
        : "keep",
    }
  })

  const needsAction = items.filter((i) => !i.isBalanced)
  const allBalanced = needsAction.length === 0

  return (
    <div className={cn(CARD_CLASS, "flex h-full flex-col overflow-hidden")}>
      <div className={CARD_HEADER_CLASS}>
        <h3 className={SECTION_TITLE_CLASS}>再平衡建议</h3>
        <span className="rounded-full bg-[#F1F3F6] px-2.5 py-1 font-mono text-[11px] font-medium text-[#5A6272]">
          ±{driftThreshold}% 漂移
        </span>
      </div>

      <div className="flex flex-col gap-3 overflow-auto p-4 sm:p-6">
        {allBalanced && (
          <div className="mb-1 flex items-center gap-2.5 rounded-xl border border-emerald-200/70 bg-emerald-50/70 px-3.5 py-2.5">
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
            <p className="text-xs font-medium text-emerald-800">资产比例健康，无需调整</p>
          </div>
        )}

        {items.map((item) => {
          const currentWidth = Math.min(item.currentPct * 100, 100)
          const targetWidth = Math.min(item.targetPct, 100)
          const isOver = item.driftPct > 0

          return (
            <div
              key={item.id}
              className={cn(
                "rounded-xl border p-3.5 transition-colors sm:p-4",
                item.isBalanced
                  ? "border-[#E6E9EF] bg-white hover:border-[#CFD5DF]"
                  : item.action === "buy"
                    ? "border-[#14161A]/15 bg-[#FAFBFD]"
                    : "border-amber-200/80 bg-amber-50/35"
              )}
            >
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2 sm:gap-3">
                <div className="flex min-w-0 items-center gap-3">
                  <AssetIcon assetId={item.id} />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium text-[#14161A]">{item.def.name}</p>
                    <p className="font-mono text-[11px] text-[#767E8F]">
                      {formatCurrencyByCode(item.currentValue, displayCurrency)}
                    </p>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2.5">
                  {!item.isBalanced && (
                    <span
                      className={cn(
                        "font-mono text-[11px] font-medium",
                        isOver ? getProfitColor(false, colorScheme) : "text-[#14161A]"
                      )}
                    >
                      {isOver ? "+" : ""}
                      {item.driftPct.toFixed(1)}%
                    </span>
                  )}
                  <span
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[11px] font-medium tracking-wide",
                      item.action === "buy"
                        ? "bg-[#14161A] text-white"
                        : item.action === "sell"
                          ? cn(
                              "border border-amber-300/80 bg-white",
                              getProfitColor(false, colorScheme)
                            )
                          : "border border-[#E6E9EF] bg-[#F4F5F7] text-[#767E8F]"
                    )}
                  >
                    {item.action === "buy" ? "补仓" : item.action === "sell" ? "减仓" : "保持"}
                    {item.action !== "keep" && (
                      <span className="font-mono">
                        {formatCurrencyByCode(
                          toDecimal(item.difference).abs().toString(),
                          displayCurrency
                        )}
                      </span>
                    )}
                  </span>
                </div>
              </div>

              <div className="relative h-2 rounded-full bg-[#EEF0F4]">
                <div
                  className="absolute inset-y-0 left-0 rounded-full transition-all duration-500"
                  style={{
                    width: `${currentWidth}%`,
                    backgroundColor: item.def.color === "#E9ECEF" ? "#BFC6D2" : item.def.color,
                    opacity: 0.8,
                  }}
                />
                <div
                  className="absolute -bottom-0.5 -top-0.5 w-0.5 rounded-full bg-[#14161A]/55 transition-all duration-500"
                  style={{ left: `${targetWidth}%` }}
                />
              </div>

              <div className="mt-1.5 flex justify-between font-mono text-[10px]">
                <span className="text-[#767E8F]">当前 {(item.currentPct * 100).toFixed(1)}%</span>
                <span className="text-[#4B5262]">目标 {item.targetPct}%</span>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
