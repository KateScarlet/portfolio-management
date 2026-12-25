import { useId, useMemo } from "react"
import {
  Area,
  CartesianGrid,
  ComposedChart,
  Line,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts"
import type { AnalyticsBenchmark, AnalyticsSeriesPoint, ColorScheme } from "../../types"
import { cn, formatCurrencyByCode, formatPercent, getProfitColor, toDecimal } from "../../utils"
import { useMediaQuery } from "../../hooks/useMediaQuery"

export type ChartMode = "nav" | "value" | "drawdown"

interface PerformanceChartProps {
  series: AnalyticsSeriesPoint[]
  mode: ChartMode
  displayCurrency: string
  colorScheme: ColorScheme
  benchmark?: AnalyticsBenchmark
}

interface ChartDatum extends AnalyticsSeriesPoint {
  totalNum: number
  principalNum: number
  drawdownPct: number
  benchmarkDrawdownPct?: number
}

const CURRENCY_SYMBOLS: Record<string, string> = {
  CNY: "¥",
  USD: "$",
  HKD: "HK$",
  EUR: "€",
  GBP: "£",
  JPY: "¥",
}

function formatCompactMoney(val: number, currency: string): string {
  const sym = CURRENCY_SYMBOLS[currency] || ""
  const abs = Math.abs(val)
  const sign = val < 0 ? "-" : ""
  if (abs >= 100000000) return `${sign}${sym}${(abs / 100000000).toFixed(2)}亿`
  if (abs >= 10000) return `${sign}${sym}${(abs / 10000).toFixed(abs >= 100000 ? 0 : 1)}万`
  return `${sign}${sym}${abs.toFixed(0)}`
}

function formatShortDate(dateStr: string): string {
  if (!dateStr) return ""
  const parts = dateStr.split("-")
  if (parts.length === 3) {
    return `${parts[1]}/${parts[2]}`
  }
  return dateStr
}

interface CustomTooltipProps {
  active?: boolean
  payload?: Array<{ payload: ChartDatum }>
  displayCurrency: string
  colorScheme: ColorScheme
  benchmark?: AnalyticsBenchmark
}

function CustomTooltip({
  active,
  payload,
  displayCurrency,
  colorScheme,
  benchmark,
}: CustomTooltipProps) {
  if (!active || !payload || payload.length === 0) return null
  const point = payload[0].payload
  const isTwrPos = point.twr >= 0
  const hasBenchPoint = Boolean(
    benchmark && !benchmark.error && point.benchmarkNav != null && point.benchmarkTwr != null
  )
  const benchTwr = point.benchmarkTwr ?? 0
  const excessTwr = point.twr - benchTwr

  return (
    <div className="min-w-44 max-w-[calc(100vw-3rem)] rounded-xl border border-[#E6E9EF] bg-white/95 p-3 text-xs shadow-[0_12px_30px_-8px_rgba(15,23,42,0.16)] backdrop-blur-sm sm:min-w-52">
      <div className="mb-2 flex items-center justify-between gap-3 border-b border-[#EEF0F4] pb-1.5">
        <span className="font-mono font-semibold text-[#14161A]">{point.date}</span>
        {point.isLive && (
          <span className="rounded-md bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 ring-1 ring-inset ring-emerald-600/20">
            实时
          </span>
        )}
      </div>
      <div className="space-y-1.5 font-mono">
        <div className="flex items-center justify-between gap-4">
          <span className="font-sans text-[#767E8F]">单位净值</span>
          <span className="font-semibold text-[#14161A]">{point.nav.toFixed(4)}</span>
        </div>
        <div className="flex items-center justify-between gap-4">
          <span className="font-sans text-[#767E8F]">区间 TWR</span>
          <span className={cn("font-semibold", getProfitColor(isTwrPos, colorScheme))}>
            {isTwrPos ? "+" : ""}
            {formatPercent(point.twr)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-4">
          <span className="font-sans text-[#767E8F]">总资产</span>
          <span className="privacy-sensitive font-medium text-[#14161A]">
            {formatCurrencyByCode(point.total, displayCurrency)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-4">
          <span className="font-sans text-[#767E8F]">净投入</span>
          <span className="privacy-sensitive text-[#4B5262]">
            {formatCurrencyByCode(point.principal, displayCurrency)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-4">
          <span className="font-sans text-[#767E8F]">当前回撤</span>
          <span
            className={cn(
              "font-medium",
              point.drawdown < 0 ? getProfitColor(false, colorScheme) : "text-[#4B5262]"
            )}
          >
            {formatPercent(point.drawdown)}
          </span>
        </div>

        {hasBenchPoint && benchmark && (
          <div className="mt-1.5 space-y-1.5 border-t border-[#EEF0F4] pt-1.5">
            <div className="flex items-center justify-between gap-4">
              <span className="font-sans text-indigo-700">{benchmark.name} 净值</span>
              <span className="font-semibold text-indigo-700">
                {point.benchmarkNav?.toFixed(4)}
              </span>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="font-sans text-[#767E8F]">{benchmark.name} 收益</span>
              <span className={cn("font-medium", getProfitColor(benchTwr >= 0, colorScheme))}>
                {benchTwr > 0 ? "+" : ""}
                {formatPercent(benchTwr)}
              </span>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="font-sans text-[#767E8F]">超额收益</span>
              <span className={cn("font-semibold", getProfitColor(excessTwr >= 0, colorScheme))}>
                {excessTwr > 0 ? "+" : ""}
                {formatPercent(excessTwr)}
              </span>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

export default function PerformanceChart({
  series,
  mode,
  displayCurrency,
  colorScheme,
  benchmark,
}: PerformanceChartProps) {
  const isSmUp = useMediaQuery("(min-width: 640px)")
  const rawId = useId()
  const safeId = rawId.replace(/:/g, "")
  const navGradId = `navGrad-${safeId}`
  const valGradId = `valGrad-${safeId}`
  const ddGradId = `ddGrad-${safeId}`
  const drawdownColor = colorScheme === "red-up" ? "#059669" : "#EA580C"

  const data = useMemo<ChartDatum[]>(
    () =>
      series.map((p) => ({
        ...p,
        totalNum: toDecimal(p.total).toNumber(),
        principalNum: toDecimal(p.principal).toNumber(),
        drawdownPct: p.drawdown * 100,
        benchmarkDrawdownPct: p.benchmarkDrawdown != null ? p.benchmarkDrawdown * 100 : undefined,
      })),
    [series]
  )

  const hasBenchmarkSeries = Boolean(
    benchmark && !benchmark.error && series.some((p) => p.benchmarkNav != null)
  )

  const minDrawdownPct = useMemo(() => {
    const vals = [-1, ...data.map((d) => d.drawdownPct)]
    if (hasBenchmarkSeries) {
      for (const d of data) {
        if (d.benchmarkDrawdownPct != null) vals.push(d.benchmarkDrawdownPct)
      }
    }
    return Math.min(...vals) * 1.1
  }, [data, hasBenchmarkSeries])

  const chartMargin = isSmUp
    ? { top: 12, right: 12, left: 4, bottom: 4 }
    : { top: 10, right: 6, left: 0, bottom: 2 }
  const tickFontSize = isSmUp ? 11 : 10

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-end gap-x-4 gap-y-1 px-1 text-[11px] text-[#767E8F]">
        {mode === "nav" && (
          <>
            <span className="inline-flex items-center gap-1.5">
              <span className="h-0.5 w-3.5 rounded-full bg-[#14161A]" aria-hidden="true" />
              单位净值
            </span>
            {hasBenchmarkSeries && benchmark && (
              <span className="inline-flex items-center gap-1.5 text-indigo-700">
                <span
                  className="w-3.5 border-t-2 border-dashed border-[#4F46E5]"
                  aria-hidden="true"
                />
                {benchmark.name}
              </span>
            )}
            <span className="inline-flex items-center gap-1.5">
              <span className="w-3.5 border-t border-dashed border-[#BFC6D2]" aria-hidden="true" />
              基准 1.0000
            </span>
          </>
        )}
        {mode === "value" && (
          <>
            <span className="inline-flex items-center gap-1.5">
              <span className="h-0.5 w-3.5 rounded-full bg-[#14161A]" aria-hidden="true" />
              总资产
            </span>
            <span className="inline-flex items-center gap-1.5">
              <span
                className="w-3.5 border-t-2 border-dashed border-[#868E96]"
                aria-hidden="true"
              />
              净投入
            </span>
          </>
        )}
        {mode === "drawdown" && (
          <>
            <span className="inline-flex items-center gap-1.5">
              <span
                className="h-0.5 w-3.5 rounded-full"
                style={{ backgroundColor: drawdownColor }}
                aria-hidden="true"
              />
              相对峰值回撤
            </span>
            {hasBenchmarkSeries && benchmark && (
              <span className="inline-flex items-center gap-1.5 text-indigo-700">
                <span
                  className="w-3.5 border-t-2 border-dashed border-[#4F46E5]"
                  aria-hidden="true"
                />
                {benchmark.name} 回撤
              </span>
            )}
          </>
        )}
      </div>
      <div className={cn("h-60 w-full sm:h-80", mode === "value" && "privacy-chart-yaxis")}>
        <ResponsiveContainer width="100%" height="100%">
          <ComposedChart data={data} margin={chartMargin}>
            <defs>
              <linearGradient id={navGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#14161A" stopOpacity={0.14} />
                <stop offset="100%" stopColor="#14161A" stopOpacity={0.01} />
              </linearGradient>
              <linearGradient id={valGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#14161A" stopOpacity={0.12} />
                <stop offset="100%" stopColor="#14161A" stopOpacity={0.01} />
              </linearGradient>
              <linearGradient id={ddGradId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={drawdownColor} stopOpacity={0.04} />
                <stop offset="100%" stopColor={drawdownColor} stopOpacity={0.22} />
              </linearGradient>
            </defs>

            <CartesianGrid strokeDasharray="3 3" stroke="#EEF0F4" vertical={false} />
            <XAxis
              dataKey="date"
              tickFormatter={formatShortDate}
              tick={{ fontSize: tickFontSize, fill: "#767E8F", fontFamily: "var(--font-mono)" }}
              axisLine={{ stroke: "#E6E9EF" }}
              tickLine={false}
              minTickGap={28}
            />

            {mode === "nav" && (
              <>
                <YAxis
                  domain={["auto", "auto"]}
                  tickFormatter={(v: number) => v.toFixed(2)}
                  tick={{ fontSize: tickFontSize, fill: "#767E8F", fontFamily: "var(--font-mono)" }}
                  axisLine={false}
                  tickLine={false}
                  width={isSmUp ? 48 : 40}
                />
                <ReferenceLine y={1} stroke="#BFC6D2" strokeDasharray="4 4" />
                <Tooltip
                  allowEscapeViewBox={{ x: false, y: false }}
                  content={
                    <CustomTooltip
                      displayCurrency={displayCurrency}
                      colorScheme={colorScheme}
                      benchmark={benchmark}
                    />
                  }
                />
                <Area
                  type="monotone"
                  dataKey="nav"
                  name="单位净值"
                  stroke="#14161A"
                  strokeWidth={2}
                  fill={`url(#${navGradId})`}
                  animationDuration={300}
                  dot={false}
                  activeDot={{ r: 4, fill: "#14161A", stroke: "#fff", strokeWidth: 2 }}
                />
                {hasBenchmarkSeries && benchmark && (
                  <Line
                    type="monotone"
                    dataKey="benchmarkNav"
                    name={benchmark.name}
                    stroke="#4F46E5"
                    strokeWidth={1.75}
                    strokeDasharray="5 3"
                    animationDuration={300}
                    dot={false}
                    connectNulls
                    activeDot={{ r: 3.5, fill: "#4F46E5", stroke: "#fff", strokeWidth: 1.5 }}
                  />
                )}
              </>
            )}

            {mode === "value" && (
              <>
                <YAxis
                  domain={["auto", "auto"]}
                  tickFormatter={(v: number) => formatCompactMoney(v, displayCurrency)}
                  tick={{ fontSize: tickFontSize, fill: "#767E8F", fontFamily: "var(--font-mono)" }}
                  axisLine={false}
                  tickLine={false}
                  width={isSmUp ? 64 : 52}
                />
                <Tooltip
                  allowEscapeViewBox={{ x: false, y: false }}
                  content={
                    <CustomTooltip
                      displayCurrency={displayCurrency}
                      colorScheme={colorScheme}
                      benchmark={benchmark}
                    />
                  }
                />
                <Area
                  type="monotone"
                  dataKey="totalNum"
                  name="总资产"
                  stroke="#14161A"
                  strokeWidth={2}
                  fill={`url(#${valGradId})`}
                  animationDuration={300}
                  dot={false}
                  activeDot={{ r: 4, fill: "#14161A", stroke: "#fff", strokeWidth: 2 }}
                />
                <Line
                  type="monotone"
                  dataKey="principalNum"
                  name="净投入"
                  stroke="#868E96"
                  strokeWidth={1.75}
                  strokeDasharray="5 4"
                  animationDuration={300}
                  dot={false}
                  activeDot={{ r: 3.5, fill: "#868E96", stroke: "#fff", strokeWidth: 1.5 }}
                />
              </>
            )}

            {mode === "drawdown" && (
              <>
                <YAxis
                  domain={[minDrawdownPct, 0]}
                  tickFormatter={(v: number) => `${v.toFixed(1)}%`}
                  tick={{ fontSize: tickFontSize, fill: "#767E8F", fontFamily: "var(--font-mono)" }}
                  axisLine={false}
                  tickLine={false}
                  width={isSmUp ? 52 : 44}
                />
                <ReferenceLine y={0} stroke="#BFC6D2" />
                <Tooltip
                  allowEscapeViewBox={{ x: false, y: false }}
                  content={
                    <CustomTooltip
                      displayCurrency={displayCurrency}
                      colorScheme={colorScheme}
                      benchmark={benchmark}
                    />
                  }
                />
                <Area
                  type="monotone"
                  dataKey="drawdownPct"
                  name="回撤"
                  baseValue={0}
                  stroke={drawdownColor}
                  strokeWidth={1.75}
                  fill={`url(#${ddGradId})`}
                  animationDuration={300}
                  dot={false}
                  activeDot={{ r: 4, fill: drawdownColor, stroke: "#fff", strokeWidth: 2 }}
                />
                {hasBenchmarkSeries && benchmark && (
                  <Line
                    type="monotone"
                    dataKey="benchmarkDrawdownPct"
                    name={`${benchmark.name} 回撤`}
                    stroke="#4F46E5"
                    strokeWidth={1.5}
                    strokeDasharray="5 3"
                    animationDuration={300}
                    dot={false}
                    connectNulls
                    activeDot={{ r: 3.5, fill: "#4F46E5", stroke: "#fff", strokeWidth: 1.5 }}
                  />
                )}
              </>
            )}
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}
