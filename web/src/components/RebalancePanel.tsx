import React, { useContext, useMemo, useState } from "react"
import {
  AlertCircle,
  ArrowRight,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  Sparkles,
} from "lucide-react"
import { AssetId, ColorScheme, CORE_DEFAULT_ASSETS, MergedHolding } from "../types"
import AssetIcon from "./AssetIcon"
import { ToastContext } from "./toast-context"
import { cn, formatCurrencyByCode, formatShares, getProfitColor, toDecimal } from "../utils"
import { RebalanceMode, computeRebalancePlan, formatRebalancePlanText } from "./rebalance/engine"
import {
  BADGE_BUY,
  BADGE_NEUTRAL,
  BADGE_SELL,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  INPUT_COMPACT_CLASS,
  SECTION_TITLE_CLASS,
} from "./ui/styles"

interface RebalancePanelProps {
  assets: Partial<Record<AssetId, string>>
  total: string
  driftThreshold: number
  colorScheme: ColorScheme
  targetPcts: Partial<Record<AssetId, number>>
  displayCurrency: string
  holdings?: MergedHolding[]
  availableFundsTotal?: string
  exchangeRates?: Record<string, string>
  onInspectAsset?: (assetId: AssetId) => void
}

const MODE_OPTIONS: { value: RebalanceMode; label: string }[] = [
  { value: "standard", label: "标准买卖" },
  { value: "buy-only", label: "只买不卖" },
  { value: "sell-only", label: "提现减仓" },
]

function toCleanAmountInput(raw: string): string {
  const d = toDecimal(raw)
  if (!d.isFinite() || d.lte(0)) return ""
  return d
    .toDecimalPlaces(2)
    .toFixed()
    .replace(/\.0+$|(\.\d*?)0+$/, "$1")
}

export default function RebalancePanel({
  assets,
  total,
  driftThreshold,
  colorScheme,
  targetPcts,
  displayCurrency,
  holdings,
  availableFundsTotal,
  exchangeRates = {},
  onInspectAsset,
}: RebalancePanelProps) {
  const toast = useContext(ToastContext)
  const [mode, setMode] = useState<RebalanceMode>("standard")
  const [cashInput, setCashInput] = useState("")
  const [expandedAsset, setExpandedAsset] = useState<AssetId | null>(null)
  const [copied, setCopied] = useState(false)

  const plan = useMemo(
    () =>
      computeRebalancePlan({
        assets,
        total,
        driftThreshold,
        targetPcts,
        mode,
        cashAmount: mode === "standard" ? "0" : cashInput,
        holdings,
        availableFundsTotal,
        displayCurrency,
        exchangeRates,
      }),
    [
      assets,
      total,
      driftThreshold,
      targetPcts,
      mode,
      cashInput,
      holdings,
      availableFundsTotal,
      displayCurrency,
      exchangeRates,
    ]
  )

  if (toDecimal(total).isZero()) {
    return null
  }

  const unallocatedCashD = toDecimal(plan.unallocatedCash)
  const investedTotalD = toDecimal(plan.investedTotal)
  const fullRebalanceCashD = toDecimal(plan.fullRebalanceCashNeeded)
  const totalBuyD = toDecimal(plan.totalBuy)
  const totalSellD = toDecimal(plan.totalSell)
  const hasActionable = totalBuyD.gt(0) || totalSellD.gt(0)

  const handleModeChange = (nextMode: RebalanceMode) => {
    setMode(nextMode)
    if (nextMode === "buy-only" && cashInput.trim() === "" && unallocatedCashD.gt(0)) {
      setCashInput(toCleanAmountInput(plan.unallocatedCash))
    } else if (nextMode === "sell-only" && mode === "buy-only") {
      setCashInput("")
    }
  }

  const handleUseAvailableFunds = () => {
    setMode("buy-only")
    setCashInput(toCleanAmountInput(plan.unallocatedCash))
  }

  const handleAddBuyCash = (delta: number) => {
    const current = toDecimal(cashInput || "0")
    const next = current.isFinite() && current.gt(0) ? current.plus(delta) : toDecimal(delta)
    setCashInput(toCleanAmountInput(next.toString()))
  }

  const handleCopyPlan = async () => {
    const text = formatRebalancePlanText(plan, displayCurrency)
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text)
      }
      setCopied(true)
      toast?.showToast("再平衡方案已复制", "success")
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      toast?.showToast("复制失败，请手动复制", "error")
    }
  }

  const presetBtnClass =
    "rounded-full border border-[#DCE0E8] bg-white px-2.5 py-1 text-[11px] font-medium text-[#5A6272] transition-colors hover:border-[#BFC6D2] hover:text-[#14161A]"

  return (
    <div className={cn(CARD_CLASS, "flex h-full flex-col overflow-hidden")}>
      <div className={cn(CARD_HEADER_CLASS, "flex-wrap")}>
        <div className="flex items-center gap-2.5">
          <h3 className={SECTION_TITLE_CLASS}>再平衡建议</h3>
          <span className="rounded-full bg-[#F1F3F6] px-2.5 py-1 font-mono text-[11px] font-medium text-[#5A6272]">
            ±{driftThreshold}% 漂移
          </span>
        </div>

        <div
          role="tablist"
          aria-label="再平衡模式"
          className="grid w-full grid-cols-3 rounded-xl bg-[#EFF1F5] p-0.5 sm:inline-flex sm:w-auto"
        >
          {MODE_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              role="tab"
              aria-selected={mode === opt.value}
              onClick={() => handleModeChange(opt.value)}
              className={cn(
                "whitespace-nowrap rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-all sm:py-1",
                mode === opt.value
                  ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                  : "text-[#5A6272] hover:text-[#14161A]"
              )}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      <div className="flex flex-col gap-3 overflow-auto p-4 sm:p-6">
        {plan.hasTargetMismatch && (
          <div className="flex items-center gap-2 rounded-xl border border-amber-200/80 bg-amber-50/70 px-3.5 py-2.5 text-xs text-amber-800">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>目标配置比例合计不为 100%，建议在组合设置中确认。</span>
          </div>
        )}

        {mode === "standard" && unallocatedCashD.gt(0) && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-sky-200/70 bg-sky-50/60 px-3.5 py-2.5 text-xs text-sky-900">
            <span className="flex items-center gap-1.5">
              <Sparkles className="h-3.5 w-3.5 shrink-0 text-sky-600" />
              <span>
                可用资金{" "}
                <strong className="privacy-sensitive font-mono">
                  {formatCurrencyByCode(plan.unallocatedCash, displayCurrency)}
                </strong>
                ，可优先只买不卖降低偏离
              </span>
            </span>
            <button
              type="button"
              onClick={handleUseAvailableFunds}
              className="rounded-lg border border-sky-300/80 bg-white px-2.5 py-1 text-[11px] font-medium text-sky-800 transition-colors hover:bg-sky-100"
            >
              使用可用资金
            </button>
          </div>
        )}

        {mode !== "standard" && (
          <div className="space-y-2.5 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] p-3.5">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <label htmlFor="rebalance-cash-input" className="text-xs font-medium text-[#4B5262]">
                {mode === "buy-only" ? "新增投入资金" : "计划提现金额"}
              </label>
              <div className="flex items-center gap-2">
                <input
                  id="rebalance-cash-input"
                  type="number"
                  inputMode="decimal"
                  min="0"
                  step="any"
                  value={cashInput}
                  onChange={(e) => setCashInput(e.target.value)}
                  placeholder="输入金额"
                  className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-40")}
                />
                <span className="shrink-0 font-mono text-xs text-[#767E8F]">{displayCurrency}</span>
              </div>
            </div>

            <div className="flex flex-wrap gap-1.5">
              {mode === "buy-only" ? (
                <>
                  {unallocatedCashD.gt(0) && (
                    <button
                      type="button"
                      onClick={() => setCashInput(toCleanAmountInput(plan.unallocatedCash))}
                      className={presetBtnClass}
                    >
                      可用资金{" "}
                      <span className="privacy-sensitive">
                        {formatCurrencyByCode(plan.unallocatedCash, displayCurrency)}
                      </span>
                    </button>
                  )}
                  {fullRebalanceCashD.gt(0) && (
                    <button
                      type="button"
                      onClick={() => setCashInput(toCleanAmountInput(plan.fullRebalanceCashNeeded))}
                      className={presetBtnClass}
                    >
                      完全达标{" "}
                      <span className="privacy-sensitive">
                        {formatCurrencyByCode(plan.fullRebalanceCashNeeded, displayCurrency)}
                      </span>
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => handleAddBuyCash(5000)}
                    className={presetBtnClass}
                  >
                    +5,000
                  </button>
                  <button
                    type="button"
                    onClick={() => handleAddBuyCash(10000)}
                    className={presetBtnClass}
                  >
                    +10,000
                  </button>
                </>
              ) : (
                [10, 20, 50].map((pct) => {
                  const amt = investedTotalD.times(pct).div(100)
                  return (
                    <button
                      key={pct}
                      type="button"
                      disabled={investedTotalD.lte(0)}
                      onClick={() => setCashInput(toCleanAmountInput(amt.toString()))}
                      className={presetBtnClass}
                    >
                      提现 {pct}%
                    </button>
                  )
                })
              )}
            </div>
          </div>
        )}

        {/* Summary Impact Strip */}
        {(hasActionable || mode !== "standard") && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/70 px-3.5 py-2.5 text-xs">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[#5A6272]">
              <span>
                最大偏离{" "}
                <span className="font-mono font-medium text-[#14161A]">
                  {plan.maxDriftPct.toFixed(1)}% → {plan.projectedMaxDriftPct.toFixed(1)}%
                </span>
              </span>
              {totalBuyD.gt(0) && (
                <span>
                  预计买入{" "}
                  <span className="privacy-sensitive font-mono font-medium text-emerald-700">
                    {formatCurrencyByCode(plan.totalBuy, displayCurrency)}
                  </span>
                </span>
              )}
              {totalSellD.gt(0) && (
                <span>
                  预计卖出{" "}
                  <span className="privacy-sensitive font-mono font-medium text-amber-700">
                    {formatCurrencyByCode(plan.totalSell, displayCurrency)}
                  </span>
                </span>
              )}
              {mode === "buy-only" && fullRebalanceCashD.gt(0) && (
                <span>
                  零卖出达标需新增{" "}
                  <span className="privacy-sensitive font-mono font-medium text-[#14161A]">
                    {formatCurrencyByCode(plan.fullRebalanceCashNeeded, displayCurrency)}
                  </span>
                </span>
              )}
            </div>

            {hasActionable && (
              <button
                type="button"
                onClick={() => void handleCopyPlan()}
                className={cn(BTN_SECONDARY, "h-7 px-2.5 text-[11px] sm:h-7")}
              >
                {copied ? (
                  <Check className="h-3 w-3 text-emerald-600" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                {copied ? "已复制" : "复制方案"}
              </button>
            )}
          </div>
        )}

        {plan.allBalanced && !hasActionable && (
          <div className="mb-1 flex items-center gap-2.5 rounded-xl border border-emerald-200/70 bg-emerald-50/70 px-3.5 py-2.5">
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
            <p className="text-xs font-medium text-emerald-800">资产比例健康，无需调整</p>
          </div>
        )}

        {plan.items
          .filter(
            (item) =>
              CORE_DEFAULT_ASSETS.has(item.id) ||
              item.targetPct > 0 ||
              toDecimal(item.currentValue).gt(0) ||
              item.action !== "keep" ||
              Boolean(holdings?.some((h) => h.assetId === item.id))
          )
          .map((item) => {
            const currentWidth = Math.min(item.currentPct * 100, 100)
            const projectedWidth = Math.min(item.projectedPct * 100, 100)
            const targetWidth = Math.min(item.targetPct, 100)
            const isOver = item.driftPct > 0
            const hasHoldingsInCategory = Boolean(holdings?.some((h) => h.assetId === item.id))
            const canExpand = item.holdingSuggestions.length > 0 || hasHoldingsInCategory
            const isExpanded = expandedAsset === item.id
            const absDelta = toDecimal(item.suggestedDelta).abs()
            const showProjected =
              item.action !== "keep" &&
              Math.abs(item.projectedPct * 100 - item.currentPct * 100) >= 0.05

            return (
              <div
                key={item.id}
                className={cn(
                  "rounded-xl border p-3.5 transition-colors sm:p-4",
                  item.action === "keep"
                    ? "border-[#E6E9EF] bg-white hover:border-[#CFD5DF]"
                    : item.action === "buy"
                      ? "border-[#14161A]/15 bg-[#FAFBFD]"
                      : "border-amber-200/80 bg-amber-50/35"
                )}
              >
                <div
                  className={cn(
                    "mb-3 flex flex-wrap items-center justify-between gap-2 sm:gap-3",
                    canExpand && "cursor-pointer"
                  )}
                  onClick={
                    canExpand ? () => setExpandedAsset(isExpanded ? null : item.id) : undefined
                  }
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    {canExpand &&
                      (isExpanded ? (
                        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[#767E8F]" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#BFC6D2]" />
                      ))}
                    <AssetIcon assetId={item.id} />
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium text-[#14161A]">{item.def.name}</p>
                      <p className="privacy-sensitive font-mono text-[11px] text-[#767E8F]">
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
                        <span className="privacy-sensitive font-mono">
                          {formatCurrencyByCode(absDelta.toString(), displayCurrency)}
                        </span>
                      )}
                    </span>
                  </div>
                </div>

                <div className="relative h-2 rounded-full bg-[#EEF0F4]">
                  {showProjected && (
                    <div
                      className="absolute inset-y-0 left-0 rounded-full bg-[#14161A]/15 transition-all duration-500"
                      style={{ width: `${projectedWidth}%` }}
                    />
                  )}
                  <div
                    className="absolute inset-y-0 left-0 rounded-full transition-all duration-500"
                    style={{
                      width: `${currentWidth}%`,
                      backgroundColor: item.def.color === "#E9ECEF" ? "#BFC6D2" : item.def.color,
                      opacity: 0.85,
                    }}
                  />
                  <div
                    className="absolute -bottom-0.5 -top-0.5 w-0.5 rounded-full bg-[#14161A]/55 transition-all duration-500"
                    style={{ left: `${targetWidth}%` }}
                  />
                </div>

                <div className="mt-1.5 flex justify-between font-mono text-[10px]">
                  <span className="text-[#767E8F]">
                    当前 {(item.currentPct * 100).toFixed(1)}%
                    {showProjected && (
                      <span className="ml-1 text-[#14161A]">
                        → {(item.projectedPct * 100).toFixed(1)}%
                      </span>
                    )}
                  </span>
                  <span className="text-[#4B5262]">目标 {item.targetPct}%</span>
                </div>

                {isExpanded && canExpand && (
                  <div className="mt-3 rounded-lg border border-[#E6E9EF] bg-white p-3 text-xs">
                    <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                      <span className="font-semibold text-[#5A6272]">
                        {item.holdingSuggestions.length > 0 ? "标的执行拆分建议" : "当前持仓"}
                      </span>
                      {onInspectAsset && (
                        <button
                          type="button"
                          onClick={() => onInspectAsset(item.id)}
                          className="inline-flex items-center gap-1 text-[11px] font-medium text-[#14161A] underline underline-offset-2 hover:opacity-80"
                        >
                          在明细中查看
                          <ArrowRight className="h-3 w-3" />
                        </button>
                      )}
                    </div>

                    {item.holdingSuggestions.length > 0 ? (
                      <div className="divide-y divide-[#F1F3F6]">
                        {item.holdingSuggestions.map((hs) => {
                          const nativeText =
                            hs.amountNative && !hs.rateMissing
                              ? formatCurrencyByCode(hs.amountNative, hs.currency)
                              : formatCurrencyByCode(hs.amountDisplay, displayCurrency)
                          return (
                            <div
                              key={hs.holdingId}
                              className="flex flex-wrap items-center justify-between gap-2 py-2 first:pt-0 last:pb-0"
                            >
                              <div className="flex min-w-0 items-center gap-2">
                                <span className={hs.action === "buy" ? BADGE_BUY : BADGE_SELL}>
                                  {hs.action === "buy" ? "买入" : "卖出"}
                                </span>
                                <div className="min-w-0">
                                  <p className="truncate font-mono font-medium text-[#14161A]">
                                    {hs.symbol || hs.name}
                                  </p>
                                  {hs.symbol && (
                                    <p className="truncate text-[11px] text-[#767E8F]">{hs.name}</p>
                                  )}
                                </div>
                              </div>
                              <div className="shrink-0 text-right font-mono">
                                <p className="privacy-sensitive font-medium text-[#14161A]">
                                  {nativeText}
                                </p>
                                {hs.rateMissing ? (
                                  <p className="text-[10px] text-amber-700">缺少汇率</p>
                                ) : hs.estimatedShares ? (
                                  <p className="text-[10px] text-[#767E8F]">
                                    约 {formatShares(hs.estimatedShares)} 份
                                  </p>
                                ) : null}
                              </div>
                            </div>
                          )
                        })}
                      </div>
                    ) : (
                      <div className="flex flex-wrap gap-1.5">
                        {holdings
                          ?.filter((h) => h.assetId === item.id)
                          .map((h) => (
                            <span key={h.id} className={BADGE_NEUTRAL}>
                              {h.symbol || h.name || "手工资产"}
                            </span>
                          ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            )
          })}
      </div>
    </div>
  )
}
