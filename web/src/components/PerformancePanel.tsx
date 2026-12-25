import { useCallback, useEffect, useState } from "react"
import { AlertCircle, Camera, Clock, LoaderCircle, RefreshCw, TrendingUp } from "lucide-react"
import {
  BENCHMARK_OPTIONS,
  type AnalyticsRange,
  type BenchmarkId,
  type ColorScheme,
  type PortfolioAnalytics,
} from "../types"
import * as api from "../api"
import { cn } from "../utils"
import { useToast } from "./toast-context"
import BenchmarkSummaryBar from "./performance/BenchmarkSummaryBar"
import MetricsGrid from "./performance/MetricsGrid"
import PerformanceChart, { type ChartMode } from "./performance/PerformanceChart"
import {
  BADGE_NEUTRAL,
  BTN_PRIMARY,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  INPUT_COMPACT_CLASS,
  SECTION_TITLE_CLASS,
} from "./ui/styles"

interface PerformancePanelProps {
  portfolioId: string
  displayCurrency: string
  colorScheme: ColorScheme
  onSaveRecord: () => void | Promise<void>
  refreshToken: string
  autoSnapshotLabel?: string
}

const MODE_OPTIONS: { value: ChartMode; label: string }[] = [
  { value: "nav", label: "单位净值" },
  { value: "value", label: "资产总值" },
  { value: "drawdown", label: "回撤走势" },
]

const RANGE_OPTIONS: { value: AnalyticsRange; label: string }[] = [
  { value: "1M", label: "近1月" },
  { value: "3M", label: "近3月" },
  { value: "6M", label: "近6月" },
  { value: "YTD", label: "今年" },
  { value: "1Y", label: "近1年" },
  { value: "ALL", label: "全部" },
]

export default function PerformancePanel({
  portfolioId,
  displayCurrency,
  colorScheme,
  onSaveRecord,
  refreshToken,
  autoSnapshotLabel,
}: PerformancePanelProps) {
  const { showToast } = useToast()
  const [range, setRange] = useState<AnalyticsRange>("ALL")
  const [mode, setMode] = useState<ChartMode>("nav")
  const [benchmark, setBenchmark] = useState<BenchmarkId | "">("")
  const [reloadNonce, setReloadNonce] = useState(0)
  const requestKey = `${portfolioId}|${range}|${displayCurrency}|${benchmark}|${refreshToken}|${reloadNonce}`
  const [fetchState, setFetchState] = useState<{
    key: string
    portfolioId: string
    data: PortfolioAnalytics | null
    error: string
  }>({ key: "", portfolioId: "", data: null, error: "" })
  const [savingSnapshot, setSavingSnapshot] = useState(false)

  useEffect(() => {
    let cancelled = false
    const options = benchmark
      ? { range, currency: displayCurrency, benchmark }
      : { range, currency: displayCurrency }
    api
      .fetchPortfolioAnalytics(portfolioId, options)
      .then((res) => {
        if (!cancelled) {
          setFetchState({ key: requestKey, portfolioId, data: res, error: "" })
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setFetchState((prev) => ({
            key: requestKey,
            portfolioId,
            data: prev.portfolioId === portfolioId ? prev.data : null,
            error: err instanceof Error ? err.message : "加载收益分析失败",
          }))
        }
      })
    return () => {
      cancelled = true
    }
  }, [portfolioId, range, displayCurrency, benchmark, requestKey])

  const analytics = fetchState.portfolioId === portfolioId ? fetchState.data : null
  const loading = fetchState.key !== requestKey
  const error = fetchState.key === requestKey ? fetchState.error : ""

  const handleSaveSnapshot = useCallback(async () => {
    setSavingSnapshot(true)
    try {
      await onSaveRecord()
      showToast("已记录当前资产快照", "success")
      setReloadNonce((n) => n + 1)
    } catch (err) {
      showToast(err instanceof Error ? err.message : "记录快照失败", "error")
    } finally {
      setSavingSnapshot(false)
    }
  }, [onSaveRecord, showToast])

  const latestNav =
    analytics && analytics.series.length > 0
      ? analytics.series[analytics.series.length - 1].nav
      : null

  return (
    <section className={cn(CARD_CLASS, "overflow-hidden")}>
      <div className={cn(CARD_HEADER_CLASS, "flex-wrap")}>
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#F1F3F6] text-[#14161A]">
            <TrendingUp className="h-4.5 w-4.5" />
          </div>
          <h3 className={SECTION_TITLE_CLASS}>净值曲线与收益分析</h3>
          {analytics && <span className={BADGE_NEUTRAL}>{analytics.pointCount} 个数据点</span>}
          {autoSnapshotLabel && (
            <span className={cn(BADGE_NEUTRAL, "gap-1")}>
              <Clock className="h-3 w-3" />
              自动快照 · {autoSnapshotLabel}
            </span>
          )}
          <button
            type="button"
            onClick={() => void handleSaveSnapshot()}
            disabled={savingSnapshot}
            className={cn(BTN_SECONDARY, "h-8 px-2.5 text-xs")}
          >
            {savingSnapshot ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Camera className="h-3.5 w-3.5" />
            )}
            记录快照
          </button>
        </div>

        <div className="flex w-full flex-col gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:items-center">
          <select
            aria-label="对比基准"
            value={benchmark}
            onChange={(e) => setBenchmark(e.target.value as BenchmarkId | "")}
            className={cn(INPUT_COMPACT_CLASS, "h-9 w-full text-xs sm:h-8 sm:w-auto")}
          >
            <option value="">无对比基准</option>
            {BENCHMARK_OPTIONS.map((opt) => (
              <option key={opt.id} value={opt.id}>
                {opt.label}
              </option>
            ))}
          </select>

          <div
            role="tablist"
            aria-label="图表视图"
            className="grid w-full grid-cols-3 rounded-xl bg-[#EFF1F5] p-0.5 sm:inline-flex sm:w-auto"
          >
            {MODE_OPTIONS.map((opt) => (
              <button
                key={opt.value}
                type="button"
                role="tab"
                aria-selected={mode === opt.value}
                onClick={() => setMode(opt.value)}
                className={cn(
                  "rounded-[10px] px-2 py-1.5 text-xs font-medium transition-all sm:px-2.5 sm:py-1",
                  mode === opt.value
                    ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>

          <div
            aria-label="时间范围"
            className="grid w-full grid-cols-6 rounded-xl bg-[#EFF1F5] p-0.5 sm:inline-flex sm:w-auto"
          >
            {RANGE_OPTIONS.map((opt) => (
              <button
                key={opt.value}
                type="button"
                aria-pressed={range === opt.value}
                onClick={() => setRange(opt.value)}
                className={cn(
                  "whitespace-nowrap rounded-[10px] px-1 py-1.5 text-[11px] font-medium transition-all sm:px-2 sm:py-1 sm:text-xs",
                  range === opt.value
                    ? "bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="space-y-4 p-4 sm:space-y-5 sm:p-6">
        {error && (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-red-200/70 bg-red-50 px-4 py-3 text-xs text-red-700"
          >
            <span className="flex items-center gap-2">
              <AlertCircle className="h-4 w-4 shrink-0" />
              {error}
            </span>
            <button
              type="button"
              onClick={() => setReloadNonce((n) => n + 1)}
              className="inline-flex items-center gap-1 font-medium underline underline-offset-2"
            >
              <RefreshCw className="h-3 w-3" />
              重新加载
            </button>
          </div>
        )}

        {!analytics && loading ? (
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
              {Array.from({ length: 8 }).map((_, i) => (
                <div key={i} className="h-24 animate-pulse rounded-xl bg-[#F1F3F6]" />
              ))}
            </div>
            <div className="h-72 animate-pulse rounded-xl bg-[#F1F3F6] sm:h-80" />
          </div>
        ) : analytics ? (
          <div className={cn("space-y-5 transition-opacity", loading && "opacity-60")}>
            <MetricsGrid
              metrics={analytics.metrics}
              latestNav={latestNav}
              riskFreeRate={analytics.riskFreeRate}
              spanDays={analytics.spanDays}
              colorScheme={colorScheme}
              displayCurrency={displayCurrency}
            />

            <BenchmarkSummaryBar benchmark={analytics.benchmark} colorScheme={colorScheme} />

            {analytics.series.length >= 2 ? (
              <PerformanceChart
                series={analytics.series}
                mode={mode}
                displayCurrency={displayCurrency}
                colorScheme={colorScheme}
                benchmark={analytics.benchmark}
              />
            ) : (
              <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[#DCE0E8] bg-[#FAFBFD] px-6 py-12 text-center">
                <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-full bg-[#EFF1F5] text-[#767E8F]">
                  <TrendingUp className="h-5 w-5" />
                </div>
                <p className="text-sm font-medium text-[#14161A]">暂无足够的历史快照</p>
                <p className="mt-1 max-w-md text-xs text-[#767E8F]">
                  记录至少 2 个不同日期的快照后即可绘制历史净值曲线，也可在设置中开启定时自动快照
                </p>
                <button
                  type="button"
                  onClick={() => void handleSaveSnapshot()}
                  disabled={savingSnapshot}
                  className={cn(BTN_PRIMARY, "mt-4")}
                >
                  {savingSnapshot ? (
                    <LoaderCircle className="h-4 w-4 animate-spin" />
                  ) : (
                    <Camera className="h-4 w-4" />
                  )}
                  立即记录快照
                </button>
              </div>
            )}
          </div>
        ) : null}
      </div>
    </section>
  )
}
