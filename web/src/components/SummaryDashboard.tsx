import { useMemo } from "react"
import type { ReactNode } from "react"
import {
  AlertCircle,
  ArrowDownRight,
  ArrowUpRight,
  Layers3,
  LoaderCircle,
  PieChart,
  RefreshCw,
  WalletCards,
} from "lucide-react"
import {
  PortfolioSummary,
  ASSET_DEFINITIONS,
  ASSET_ORDER,
  CORE_DEFAULT_ASSETS,
  ColorScheme,
} from "../types"
import { cn, formatCurrencyByCode, toDecimal } from "../utils"
import SummaryAnalyticsSection from "./performance/SummaryAnalyticsSection"
import TagBreakdownView from "./tags/TagBreakdownView"
import { Modal, ModalHeader } from "./ui/Modal"
import { BADGE_NEUTRAL, BTN_PRIMARY, CARD_CLASS } from "./ui/styles"

interface Props {
  summary: PortfolioSummary | null
  colorScheme: ColorScheme
  displayCurrency: string
  loading?: boolean
  error?: string
  onRetry?: () => void
  onClose: () => void
}

function getPerformance(total: string, principal: string) {
  const totalD = toDecimal(total)
  const principalD = toDecimal(principal)
  const profit = totalD.minus(principalD)
  if (!principalD.isPositive()) return { profit, rate: null }
  const rate = profit.div(principalD).times(100).toNumber()
  return { profit, rate: Number.isFinite(rate) ? rate : null }
}

function getPercent(value: string, total: string) {
  const totalD = toDecimal(total)
  if (!totalD.isPositive()) return 0
  const percent = toDecimal(value).div(totalD).times(100).toNumber()
  return Number.isFinite(percent) ? Math.max(0, percent) : 0
}

export default function SummaryDashboard({
  summary,
  colorScheme,
  displayCurrency,
  loading = false,
  error = "",
  onRetry,
  onClose,
}: Props) {
  const sortedPortfolios = useMemo(
    () =>
      [...(summary?.portfolios ?? [])].sort((a, b) =>
        toDecimal(b.total).comparedTo(toDecimal(a.total))
      ),
    [summary]
  )

  if (!summary) {
    return (
      <DialogFrame onClose={onClose} subtitle={`统一折算为 ${displayCurrency}`}>
        <div className="flex min-h-80 flex-col items-center justify-center px-6 text-center">
          {loading ? (
            <>
              <LoaderCircle size={30} className="animate-spin text-[#767E8F]" />
              <p className="mt-4 text-sm font-medium text-[#14161A]">正在汇总全部投资组合</p>
              <p className="mt-1.5 text-xs text-[#9AA2B1]">正在折算资产、投入与收益数据…</p>
            </>
          ) : (
            <>
              <span className="flex size-12 items-center justify-center rounded-full bg-red-50 text-red-500">
                <AlertCircle size={23} />
              </span>
              <p className="mt-4 text-sm font-medium text-[#14161A]">无法加载组合汇总</p>
              <p className="mt-1.5 max-w-sm text-xs leading-5 text-[#767E8F]">
                {error || "请检查网络连接后重试"}
              </p>
              {onRetry && (
                <button type="button" onClick={onRetry} className={cn(BTN_PRIMARY, "mt-5")}>
                  <RefreshCw size={14} />
                  重新加载
                </button>
              )}
            </>
          )}
        </div>
      </DialogFrame>
    )
  }

  const greenUp = colorScheme === "green-up"
  const totalPerformance = getPerformance(summary.total, summary.principal)
  const positiveClass = greenUp ? "text-emerald-600" : "text-red-600"
  const negativeClass = greenUp ? "text-red-600" : "text-emerald-600"
  const performanceClass = (value: number) => {
    if (value > 0) return positiveClass
    if (value < 0) return negativeClass
    return "text-[#767E8F]"
  }

  const visibleAssets = ASSET_ORDER.filter(
    (id) => CORE_DEFAULT_ASSETS.has(id) || toDecimal(summary.assets[id] || "0").gt(0)
  )
  const { stops: gradientStops } = ASSET_ORDER.reduce<{ angle: number; stops: string[] }>(
    (acc, id) => {
      const percent = getPercent(summary.assets[id] || "0", summary.total)
      const start = acc.angle
      const end = start + percent * 3.6
      return {
        angle: end,
        stops:
          percent > 0
            ? [
                ...acc.stops,
                `${ASSET_DEFINITIONS[id].color} ${start}deg`,
                `${ASSET_DEFINITIONS[id].color} ${end}deg`,
              ]
            : acc.stops,
      }
    },
    { angle: 0, stops: [] }
  )
  const allocationGradient = gradientStops.length
    ? `conic-gradient(${gradientStops.join(", ")})`
    : "#EFF1F5"

  return (
    <DialogFrame
      onClose={onClose}
      subtitle={`${summary.portfolios.length} 个组合 · 统一折算为 ${displayCurrency}`}
    >
      <div className="scrollbar-thin overflow-y-auto p-3.5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] sm:p-6">
        <div className="grid grid-cols-2 gap-2.5 sm:gap-3 lg:grid-cols-4">
          <MetricCard
            label="总资产"
            value={formatCurrencyByCode(summary.total, displayCurrency)}
            hint="当前全部组合市值"
            icon={<WalletCards size={18} />}
            featured
            sensitive
          />
          <MetricCard
            label="累计投入"
            value={formatCurrencyByCode(summary.principal, displayCurrency)}
            hint="净转入本金"
            sensitive
          />
          <MetricCard
            label="累计收益"
            value={formatCurrencyByCode(totalPerformance.profit.toString(), displayCurrency)}
            hint="总资产减累计投入"
            valueClass={performanceClass(totalPerformance.profit.comparedTo(0))}
            sensitive
          />
          <MetricCard
            label="收益率"
            value={
              totalPerformance.rate === null
                ? "—"
                : `${totalPerformance.rate > 0 ? "+" : ""}${totalPerformance.rate.toFixed(2)}%`
            }
            hint={totalPerformance.rate === null ? "暂无有效投入" : "基于累计投入计算"}
            valueClass={performanceClass(totalPerformance.rate ?? 0)}
            icon={
              totalPerformance.profit.isNegative() ? (
                <ArrowDownRight size={18} />
              ) : (
                <ArrowUpRight size={18} />
              )
            }
          />
        </div>

        <div className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1.45fr)]">
          <section className={cn(CARD_CLASS, "flex flex-col p-4 sm:p-6")}>
            <div className="flex items-center gap-2">
              <PieChart size={17} className="text-[#767E8F]" />
              <h3 className="text-sm font-semibold text-[#14161A]">资产配置</h3>
            </div>

            <div className="mt-6 flex flex-1 flex-col items-center gap-7 sm:flex-row sm:items-center">
              <div
                className="relative size-36 shrink-0 rounded-full sm:size-42"
                style={{ background: allocationGradient }}
                aria-label="资产配置环形图"
              >
                <div className="absolute inset-7 flex flex-col items-center justify-center rounded-full bg-white shadow-[inset_0_0_0_1px_#EEF0F4]">
                  <span className="text-[11px] text-[#767E8F]">总资产</span>
                  <span className="privacy-sensitive mt-1 max-w-27 truncate font-mono text-sm font-semibold text-[#14161A]">
                    {formatCurrencyByCode(summary.total, displayCurrency)}
                  </span>
                </div>
              </div>

              <div className="grid w-full grid-cols-2 gap-2.5 sm:gap-x-5 sm:gap-y-4">
                {visibleAssets.map((id) => {
                  const value = summary.assets[id] || "0"
                  const percent = getPercent(value, summary.total)
                  return (
                    <div
                      key={id}
                      className="min-w-0 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] p-3"
                    >
                      <div className="flex items-center gap-2">
                        <span
                          className="size-2.5 shrink-0 rounded-full ring-1 ring-black/10"
                          style={{ backgroundColor: ASSET_DEFINITIONS[id].color }}
                        />
                        <span className="truncate text-xs text-[#5A6272]">
                          {ASSET_DEFINITIONS[id].name}
                        </span>
                      </div>
                      <p className="mt-1.5 font-mono text-base font-semibold text-[#14161A]">
                        {percent.toFixed(1)}%
                      </p>
                      <p className="privacy-sensitive mt-0.5 truncate font-mono text-[11px] text-[#767E8F]">
                        {formatCurrencyByCode(value, displayCurrency)}
                      </p>
                    </div>
                  )
                })}
              </div>
            </div>
          </section>

          <section className={cn(CARD_CLASS, "overflow-hidden")}>
            <div className="flex items-center justify-between border-b border-[#EEF0F4] px-5 py-4 sm:px-6">
              <div>
                <h3 className="text-sm font-semibold text-[#14161A]">组合表现</h3>
                <p className="mt-0.5 text-[11px] text-[#767E8F]">按当前资产从高到低排列</p>
              </div>
              <span className={cn(BADGE_NEUTRAL, "rounded-full px-2.5 py-1")}>
                {sortedPortfolios.length} 个组合
              </span>
            </div>

            {sortedPortfolios.length === 0 ? (
              <div className="flex min-h-56 flex-col items-center justify-center px-6 text-center">
                <Layers3 size={28} strokeWidth={1.4} className="text-[#9AA2B1]" />
                <p className="mt-3 text-sm font-medium text-[#374151]">暂无投资组合</p>
                <p className="mt-1 text-xs text-[#767E8F]">创建组合后，其表现会显示在这里</p>
              </div>
            ) : (
              <div className="divide-y divide-[#EEF0F4]">
                {sortedPortfolios.map((portfolio, index) => {
                  const performance = getPerformance(portfolio.total, portfolio.principal)
                  const share = getPercent(portfolio.total, summary.total)
                  return (
                    <article
                      key={portfolio.id}
                      className="px-4 py-3.5 transition-colors hover:bg-[#FAFBFD] sm:px-6 sm:py-4"
                    >
                      <div className="flex items-start gap-3">
                        <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg bg-[#EFF1F5] font-mono text-[11px] font-semibold text-[#4B5262]">
                          {String(index + 1).padStart(2, "0")}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-start justify-between gap-4">
                            <div className="min-w-0">
                              <h4 className="truncate text-sm font-semibold text-[#14161A]">
                                {portfolio.name}
                              </h4>
                              <p className="mt-1 text-[11px] text-[#767E8F]">
                                占总资产 {share.toFixed(1)}%
                              </p>
                            </div>
                            <div className="shrink-0 text-right">
                              <p className="privacy-sensitive font-mono text-sm font-semibold text-[#14161A]">
                                {formatCurrencyByCode(portfolio.total, displayCurrency)}
                              </p>
                              <p
                                className={cn(
                                  "mt-1 font-mono text-xs font-medium",
                                  performanceClass(performance.rate ?? 0)
                                )}
                              >
                                {performance.rate === null
                                  ? "—"
                                  : `${performance.rate > 0 ? "+" : ""}${performance.rate.toFixed(2)}%`}
                              </p>
                            </div>
                          </div>

                          <div className="mt-3 flex h-1.5 overflow-hidden rounded-full bg-[#EFF1F5]">
                            {ASSET_ORDER.map((id) => {
                              const percent = getPercent(
                                portfolio.assets[id] || "0",
                                portfolio.total
                              )
                              return (
                                <span
                                  key={id}
                                  style={{
                                    width: `${percent}%`,
                                    backgroundColor: ASSET_DEFINITIONS[id].color,
                                  }}
                                />
                              )
                            })}
                          </div>
                          <div className="mt-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-[11px] text-[#767E8F]">
                            <span>
                              投入{" "}
                              <span className="privacy-sensitive font-mono">
                                {formatCurrencyByCode(portfolio.principal, displayCurrency)}
                              </span>
                            </span>
                            <span
                              className={cn(
                                "font-mono",
                                performanceClass(performance.profit.comparedTo(0))
                              )}
                            >
                              收益{" "}
                              <span className="privacy-sensitive">
                                {formatCurrencyByCode(
                                  performance.profit.toString(),
                                  displayCurrency
                                )}
                              </span>
                            </span>
                          </div>
                        </div>
                      </div>
                    </article>
                  )
                })}
              </div>
            )}
          </section>
        </div>

        {summary.tags && summary.tags.length > 0 && (
          <TagBreakdownView
            variant="full"
            displayCurrency={displayCurrency}
            colorScheme={colorScheme}
            holdingsTotal={summary.holdingsTotal ?? summary.total}
            items={summary.tags}
            untagged={summary.untagged}
            groupUntagged={summary.groupUntagged}
          />
        )}

        {summary.portfolios.length > 0 && (
          <SummaryAnalyticsSection displayCurrency={displayCurrency} colorScheme={colorScheme} />
        )}
      </div>
    </DialogFrame>
  )
}

function DialogFrame({
  children,
  subtitle,
  onClose,
}: {
  children: ReactNode
  subtitle: string
  onClose: () => void
}) {
  return (
    <Modal
      onClose={onClose}
      titleId="portfolio-summary-title"
      maxWidthClass="max-w-6xl"
      backdropAlign="responsive"
      lockScroll
      panelClassName="bg-[#F4F5F7] sm:max-h-[88vh]"
    >
      <ModalHeader
        title="投资组合汇总"
        subtitle={subtitle}
        titleId="portfolio-summary-title"
        icon={<Layers3 size={19} strokeWidth={1.8} />}
        iconClassName="bg-[#14161A] text-white"
        onClose={onClose}
        closeLabel="关闭投资组合汇总"
      />
      {children}
    </Modal>
  )
}

function MetricCard({
  label,
  value,
  hint,
  icon,
  featured = false,
  sensitive = false,
  valueClass = "text-[#14161A]",
}: {
  label: string
  value: string
  hint: string
  icon?: ReactNode
  featured?: boolean
  sensitive?: boolean
  valueClass?: string
}) {
  return (
    <div
      className={cn(
        "min-w-0 rounded-2xl border p-3.5 sm:p-5",
        featured
          ? "border-[#14161A] bg-[#14161A] text-white shadow-[0_8px_24px_-8px_rgba(20,22,26,0.35)]"
          : "border-[#E6E9EF] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.03)]"
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <p className={featured ? "text-xs text-white/65" : "text-xs text-[#767E8F]"}>{label}</p>
        {icon && <span className={featured ? "text-white/75" : valueClass}>{icon}</span>}
      </div>
      <p
        className={cn(
          "mt-3 truncate font-mono text-base font-semibold tracking-tight sm:text-xl",
          sensitive && "privacy-sensitive",
          featured ? "text-white" : valueClass
        )}
      >
        {value}
      </p>
      <p className={cn("mt-2 truncate text-[11px]", featured ? "text-white/50" : "text-[#9AA2B1]")}>
        {hint}
      </p>
    </div>
  )
}
