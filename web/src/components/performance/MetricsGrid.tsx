import { useEffect, useRef, useState } from "react"
import { Info } from "lucide-react"
import { AnalyticsMetrics, ColorScheme } from "../../types"
import { cn, formatCurrencyByCode, formatPercent, getProfitColor } from "../../utils"

interface MetricsGridProps {
  metrics: AnalyticsMetrics
  latestNav: number | null
  riskFreeRate: number
  spanDays: number
  colorScheme: ColorScheme
  displayCurrency: string
}

function formatSignedPercent(value: number): string {
  const prefix = value > 0 ? "+" : ""
  return `${prefix}${formatPercent(value)}`
}

function getSharpeLabel(sharpe: number): { label: string; className: string } {
  if (sharpe >= 2) {
    return {
      label: "优秀",
      className: "bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-600/20",
    }
  }
  if (sharpe >= 1) {
    return {
      label: "良好",
      className: "bg-sky-50 text-sky-700 ring-1 ring-inset ring-sky-600/20",
    }
  }
  if (sharpe >= 0) {
    return {
      label: "一般",
      className: "bg-[#EFF1F5] text-[#4B5262]",
    }
  }
  return {
    label: "偏弱",
    className: "bg-red-50 text-red-700 ring-1 ring-inset ring-red-600/15",
  }
}

export default function MetricsGrid({
  metrics,
  latestNav,
  riskFreeRate,
  spanDays,
  colorScheme,
  displayCurrency,
}: MetricsGridProps) {
  const [activeTooltip, setActiveTooltip] = useState<string | null>(null)
  const gridRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!activeTooltip) return
    const handlePointerDown = (event: MouseEvent) => {
      if (gridRef.current && !gridRef.current.contains(event.target as Node)) {
        setActiveTooltip(null)
      }
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setActiveTooltip(null)
    }
    document.addEventListener("mousedown", handlePointerDown)
    document.addEventListener("keydown", handleKeyDown)
    return () => {
      document.removeEventListener("mousedown", handlePointerDown)
      document.removeEventListener("keydown", handleKeyDown)
    }
  }, [activeTooltip])

  const sharpeMeta = metrics.sharpeRatio !== null ? getSharpeLabel(metrics.sharpeRatio) : null
  const drawdownSub =
    metrics.maxDrawdownPeakDate && metrics.maxDrawdownTroughDate
      ? `${metrics.maxDrawdownPeakDate} → ${metrics.maxDrawdownTroughDate}`
      : metrics.currentDrawdown !== null
        ? `当前回撤 ${formatPercent(metrics.currentDrawdown)}`
        : "期间无回撤"

  const cards = [
    {
      label: "时间加权收益 (TWR)",
      tooltip: "采用 Modified Dietz 链式法消除外部资金进出影响，反映组合真实投资能力",
      value: metrics.twr !== null ? formatSignedPercent(metrics.twr) : "—",
      valueClass:
        metrics.twr !== null ? getProfitColor(metrics.twr >= 0, colorScheme) : "text-[#9AA2B1]",
      sub:
        latestNav !== null
          ? `单位净值 ${latestNav.toFixed(4)}`
          : `区间盈亏 ${formatCurrencyByCode(metrics.periodProfit, displayCurrency)}`,
      subSensitive: latestNav === null,
    },
    {
      label: "年化收益率 (CAGR)",
      tooltip: "基于时间加权收益率按实际自然天数复利年化：(1 + TWR)^(365.25/天数) - 1",
      value:
        metrics.annualizedReturn !== null ? formatSignedPercent(metrics.annualizedReturn) : "—",
      valueClass:
        metrics.annualizedReturn !== null
          ? getProfitColor(metrics.annualizedReturn >= 0, colorScheme)
          : "text-[#9AA2B1]",
      sub: spanDays < 7 ? "周期不足 7 天" : "基于 TWR 年化",
    },
    {
      label: "内部收益率 (XIRR)",
      tooltip: "资金加权年化收益率，考虑每笔外部资金转入/转出时间点对投资者实际回报的影响",
      value: metrics.xirr !== null ? formatSignedPercent(metrics.xirr) : "—",
      valueClass:
        metrics.xirr !== null ? getProfitColor(metrics.xirr >= 0, colorScheme) : "text-[#9AA2B1]",
      sub: "资金加权年化",
    },
    {
      label: "最大回撤 (Max DD)",
      tooltip: "区间内单位净值从历史峰值跌落至谷底的最大幅度",
      value: metrics.maxDrawdown !== null ? formatPercent(metrics.maxDrawdown) : "—",
      valueClass:
        metrics.maxDrawdown === null
          ? "text-[#9AA2B1]"
          : metrics.maxDrawdown < 0
            ? getProfitColor(false, colorScheme)
            : "text-[#14161A]",
      sub: drawdownSub,
    },
    {
      label: "夏普比率 (Sharpe)",
      tooltip: "每承担一单位年化波动率所获得的超额收益：(年化收益 - 无风险利率) / 年化波动率",
      value: metrics.sharpeRatio !== null ? metrics.sharpeRatio.toFixed(2) : "—",
      valueClass: metrics.sharpeRatio !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      badge: sharpeMeta,
      sub: `无风险利率 ${(riskFreeRate * 100).toFixed(1)}%`,
    },
    {
      label: "索提诺比率 (Sortino)",
      tooltip: "仅使用下行偏差衡量风险调整后收益，不惩罚向上波动",
      value: metrics.sortinoRatio !== null ? metrics.sortinoRatio.toFixed(2) : "—",
      valueClass: metrics.sortinoRatio !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      sub: "仅衡量下行风险",
    },
    {
      label: "卡玛比率 (Calmar)",
      tooltip: "年化收益率与最大回撤绝对值之比，衡量回撤控制下的收益效率",
      value: metrics.calmarRatio !== null ? metrics.calmarRatio.toFixed(2) : "—",
      valueClass: metrics.calmarRatio !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      sub: "年化收益 / 最大回撤",
    },
    {
      label: "年化波动率",
      tooltip: "按不规则采样间隔时间归一化后的对数收益率年化标准差",
      value: metrics.volatility !== null ? formatPercent(metrics.volatility) : "—",
      valueClass: metrics.volatility !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      sub:
        metrics.winRate !== null ? `期间胜率 ${formatPercent(metrics.winRate)}` : "需 ≥ 3 个净值点",
    },
  ]

  return (
    <div ref={gridRef} className="grid grid-cols-2 gap-2.5 sm:gap-3 md:grid-cols-4">
      {cards.map((card, index) => {
        const isTooltipOpen = activeTooltip === card.label
        const isPrimaryMetric = index < 4
        return (
          <div
            key={card.label}
            className={cn(
              "min-w-0 rounded-xl border p-3 transition-colors sm:p-3.5",
              isPrimaryMetric
                ? "border-[#E6E9EF] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.02)] hover:border-[#CFD5DF]"
                : "border-[#EEF0F4] bg-[#FAFBFD] hover:border-[#DCE0E8]"
            )}
          >
            <div className="flex items-center justify-between gap-1.5">
              <span className="truncate text-[11px] font-medium text-[#767E8F]">{card.label}</span>
              <button
                type="button"
                onClick={() => setActiveTooltip((cur) => (cur === card.label ? null : card.label))}
                className={cn(
                  "-m-1 shrink-0 rounded-md p-1 transition-colors hover:text-[#4B5262]",
                  isTooltipOpen ? "text-[#14161A]" : "text-[#9AA2B1]"
                )}
                title={card.tooltip}
                aria-label={card.tooltip}
                aria-expanded={isTooltipOpen}
              >
                <Info className="h-3.5 w-3.5" />
              </button>
            </div>
            <div className="mt-2 flex items-center gap-2">
              <span
                className={cn(
                  "truncate font-mono text-base font-semibold tracking-tight sm:text-lg",
                  card.valueClass
                )}
              >
                {card.value}
              </span>
              {card.badge && (
                <span
                  className={cn(
                    "shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-medium",
                    card.badge.className
                  )}
                >
                  {card.badge.label}
                </span>
              )}
            </div>
            <p
              className={cn(
                "mt-1 truncate font-mono text-[11px] text-[#767E8F]",
                card.subSensitive && "privacy-sensitive"
              )}
            >
              {card.sub}
            </p>
            {isTooltipOpen && (
              <p className="mt-2 rounded-lg border border-[#E6E9EF] bg-white px-2.5 py-1.5 text-[11px] leading-relaxed text-[#4B5262]">
                {card.tooltip}
              </p>
            )}
          </div>
        )
      })}
    </div>
  )
}
