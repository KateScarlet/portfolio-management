import React, { useMemo, useState } from "react"
import Decimal from "decimal.js"
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts"
import {
  ArrowLeftRight,
  ArrowUpRight,
  ChevronDown,
  Plus,
  Repeat2,
  TrendingDown,
  TrendingUp,
} from "lucide-react"
import {
  AssetId,
  ASSET_DEFINITIONS,
  ASSET_ORDER,
  AvailableFund,
  ColorScheme,
  type Holding,
  Portfolio,
  type PortfolioTagTarget,
  type Tag,
} from "../types"
import { computePortfolioTagBreakdown } from "../lib/tagAnalytics"
import { cn, formatCurrencyByCode, formatPercent, getProfitColor, toDecimal } from "../utils"
import FundOperationDialog from "./FundOperationDialog"
import TagBreakdownView from "./tags/TagBreakdownView"
import { CARD_CLASS } from "./ui/styles"

type OperationType = "transfer_in" | "transfer_out" | "transfer" | "convert"

interface DashboardProps {
  assets: Partial<Record<AssetId, string>>
  total: string
  totalAssets: string
  principal: string
  totalFees: string
  colorScheme: ColorScheme
  availableFunds: AvailableFund[]
  exchangeRates: Record<string, string>
  portfolios: Portfolio[]
  currentPortfolioId: string
  onRefreshFunds: () => void
  displayCurrency: string
  targetPcts?: Partial<Record<AssetId, number>>
  activeAssetFilter?: AssetId | "all"
  onSelectAsset?: (assetId: AssetId) => void
  holdings?: Holding[]
  tags?: Tag[]
  tagTargets?: PortfolioTagTarget[]
  driftThreshold?: number
  activeTagFilter?: string
  onSelectTag?: (tagId: string) => void
  onManageTags?: (initialTab?: "tags" | "targets") => void
}

const FUND_BTN_CLASS =
  "inline-flex min-h-10 items-center justify-center gap-1.5 rounded-xl border border-[#E6E9EF] bg-white px-2 py-2 text-xs font-medium text-[#374151] shadow-[0_1px_2px_rgba(15,23,42,0.02)] transition-all hover:border-[#BFC6D2] hover:text-[#14161A] hover:shadow-xs active:scale-[0.98] sm:min-h-9"

export default function Dashboard({
  assets,
  total,
  totalAssets,
  principal,
  totalFees,
  colorScheme,
  availableFunds,
  exchangeRates,
  portfolios,
  currentPortfolioId,
  onRefreshFunds,
  displayCurrency,
  targetPcts,
  activeAssetFilter = "all",
  onSelectAsset,
  holdings = [],
  tags,
  tagTargets = [],
  driftThreshold = 5,
  activeTagFilter = "all",
  onSelectTag,
  onManageTags,
}: DashboardProps) {
  const [showDetails, setShowDetails] = useState(false)
  const [hoveredAsset, setHoveredAsset] = useState<AssetId | null>(null)
  const [viewMode, setViewMode] = useState<"assets" | "tags">("assets")
  const [fundOperation, setFundOperation] = useState<{
    type: OperationType
    currency?: string
  } | null>(null)

  const tagBreakdown = useMemo(
    () =>
      tags
        ? computePortfolioTagBreakdown(
            holdings,
            tags,
            tagTargets,
            displayCurrency,
            exchangeRates,
            driftThreshold
          )
        : null,
    [holdings, tags, tagTargets, displayCurrency, exchangeRates, driftThreshold]
  )

  const chartData = ASSET_ORDER.map((id) => {
    const value = toDecimal(assets[id] || "0").toNumber()
    return {
      id,
      name: ASSET_DEFINITIONS[id].name,
      value,
      color: ASSET_DEFINITIONS[id].color,
    }
  }).filter((item) => toDecimal(item.value).gt(0))

  const visibleAssets = ASSET_ORDER.filter(
    (id) =>
      toDecimal(assets[id] || "0").gt(0) ||
      (targetPcts?.[id] ?? 0) > 0 ||
      activeAssetFilter === id ||
      holdings.some((h) => h.assetId === id)
  )

  const totalD = toDecimal(total)
  const principalD = toDecimal(principal)
  const profit = totalD.minus(principalD)
  const returnRate = principalD.isPositive() ? profit.div(principalD).toNumber() : 0
  const isPositive = profit.gte(0)

  const totalFunds = availableFunds.reduce((sum, f) => {
    const rate = exchangeRates[f.currency]
    return rate ? sum.plus(toDecimal(f.amount).times(rate)) : sum
  }, new Decimal(0))

  return (
    <div className={cn(CARD_CLASS, "flex h-full flex-col p-4 sm:p-7")}>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs font-semibold tracking-[0.14em] text-[#767E8F]">总资产净值</p>

        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[#767E8F]">
          <span>
            累计投入{" "}
            <span className="privacy-sensitive font-mono font-medium text-[#4B5262]">
              {formatCurrencyByCode(principal, displayCurrency)}
            </span>
          </span>
          {toDecimal(totalFees).gt(0) && (
            <span>
              手续费{" "}
              <span className="privacy-sensitive font-mono font-medium text-[#4B5262]">
                {formatCurrencyByCode(totalFees, displayCurrency)}
              </span>
            </span>
          )}
        </div>
      </div>

      <h2 className="privacy-sensitive mb-2.5 break-all font-mono text-[1.75rem] font-semibold leading-tight tracking-tight text-[#14161A] sm:break-normal sm:text-[2.25rem]">
        {formatCurrencyByCode(total, displayCurrency)}
      </h2>

      <div className="mb-5 flex flex-wrap items-center justify-between gap-2">
        <div
          className={cn(
            "inline-flex flex-wrap items-center gap-1.5 rounded-lg border border-[#EEF0F4] bg-[#F8F9FB] px-2.5 py-1 font-mono text-xs font-medium",
            getProfitColor(isPositive, colorScheme)
          )}
        >
          {isPositive ? (
            <TrendingUp className="h-3.5 w-3.5 shrink-0" />
          ) : (
            <TrendingDown className="h-3.5 w-3.5 shrink-0" />
          )}
          <span>
            {isPositive ? "+" : ""}
            {formatPercent(returnRate)}{" "}
            <span className="privacy-sensitive">
              ({isPositive ? "+" : ""}
              {formatCurrencyByCode(profit.toString(), displayCurrency)})
            </span>
          </span>
        </div>

        {tags !== undefined && (
          <div
            role="tablist"
            aria-label="分布维度切换"
            className="inline-flex rounded-lg bg-[#EFF1F5] p-0.5 text-[11px] font-medium"
          >
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === "assets"}
              onClick={() => setViewMode("assets")}
              className={cn(
                "rounded-md px-2.5 py-1 transition-colors",
                viewMode === "assets"
                  ? "bg-white text-[#14161A] shadow-xs"
                  : "text-[#5A6272] hover:text-[#14161A]"
              )}
            >
              资产大类
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={viewMode === "tags"}
              onClick={() => setViewMode("tags")}
              className={cn(
                "rounded-md px-2.5 py-1 transition-colors",
                viewMode === "tags"
                  ? "bg-white text-[#14161A] shadow-xs"
                  : "text-[#5A6272] hover:text-[#14161A]"
              )}
            >
              标签透视
            </button>
          </div>
        )}
      </div>

      {viewMode === "tags" && tags !== undefined && tagBreakdown ? (
        <TagBreakdownView
          variant="compact"
          displayCurrency={displayCurrency}
          colorScheme={colorScheme}
          breakdown={tagBreakdown}
          tags={tags}
          activeTagFilter={activeTagFilter}
          onSelectTag={onSelectTag}
          onManageTags={onManageTags}
        />
      ) : (
        <>
          <div className="relative flex h-52 w-full justify-center sm:h-60">
            {totalD.gt(0) ? (
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={chartData}
                    cx="50%"
                    cy="50%"
                    innerRadius="60%"
                    outerRadius="80%"
                    cornerRadius={3}
                    paddingAngle={2}
                    dataKey="value"
                    stroke="none"
                    onMouseEnter={(_, index) => setHoveredAsset(chartData[index]?.id ?? null)}
                    onMouseLeave={() => setHoveredAsset(null)}
                  >
                    {chartData.map((entry) => (
                      <Cell
                        key={entry.id}
                        fill={entry.color}
                        fillOpacity={hoveredAsset && hoveredAsset !== entry.id ? 0.35 : 1}
                        style={{
                          transition: "fill-opacity 180ms ease",
                          cursor: onSelectAsset ? "pointer" : "default",
                        }}
                        onClick={onSelectAsset ? () => onSelectAsset(entry.id) : undefined}
                      />
                    ))}
                  </Pie>
                  <Tooltip
                    wrapperStyle={{ zIndex: 10 }}
                    content={({ active, payload }) => {
                      if (!active || !payload || payload.length === 0) return null
                      const item = payload[0]
                      return (
                        <div className="rounded-xl border border-[#E6E9EF] bg-white px-3 py-2 text-xs shadow-[0_8px_24px_-6px_rgba(15,23,42,0.1)]">
                          <span className="text-[#5A6272]">{item.name}：</span>
                          <span className="privacy-sensitive font-mono font-medium text-[#14161A]">
                            {formatCurrencyByCode(String(item.value ?? 0), displayCurrency)}
                          </span>
                        </div>
                      )
                    }}
                  />
                </PieChart>
              </ResponsiveContainer>
            ) : (
              <div className="absolute inset-0 flex flex-col items-center justify-center">
                <div className="flex h-36 w-36 flex-col items-center justify-center rounded-full border-16 border-[#F1F3F6] sm:h-44 sm:w-44">
                  <p className="font-mono text-2xl font-medium text-[#14161A]">0.00</p>
                  <p className="mt-1 text-[11px] font-medium tracking-wider text-[#9AA2B1]">
                    暂无数据
                  </p>
                </div>
              </div>
            )}
            {totalD.gt(0) && (
              <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-4 text-center">
                {hoveredAsset ? (
                  <>
                    <p className="font-mono text-2xl font-semibold tracking-tight text-[#14161A]">
                      {formatPercent(
                        toDecimal(totalAssets).gt(0)
                          ? toDecimal(assets[hoveredAsset] || "0")
                              .div(totalAssets)
                              .toNumber()
                          : 0
                      )}
                    </p>
                    <p className="mt-0.5 text-[11px] font-medium text-[#5A6272]">
                      {ASSET_DEFINITIONS[hoveredAsset].name}
                    </p>
                    <p className="privacy-sensitive mt-0.5 max-w-28 truncate font-mono text-[10px] text-[#9AA2B1]">
                      {formatCurrencyByCode(assets[hoveredAsset] || "0", displayCurrency)}
                    </p>
                  </>
                ) : (
                  <>
                    <p
                      className={cn(
                        "font-mono text-2xl font-semibold tracking-tight",
                        getProfitColor(isPositive, colorScheme)
                      )}
                    >
                      {isPositive ? "+" : ""}
                      {formatPercent(returnRate)}
                    </p>
                    <p className="mt-1 text-[11px] font-medium tracking-wider text-[#9AA2B1]">
                      累计收益
                    </p>
                  </>
                )}
              </div>
            )}
          </div>

          {visibleAssets.length > 0 && (
            <div className="mt-6 grid grid-cols-2 gap-2.5">
              {visibleAssets.map((id) => {
                const value = assets[id] || "0"
                const percentage = toDecimal(totalAssets).gt(0)
                  ? toDecimal(value).div(totalAssets).toNumber()
                  : 0
                const def = ASSET_DEFINITIONS[id]
                const isSelected = activeAssetFilter === id
                const isHovered = hoveredAsset === id

                return (
                  <button
                    key={id}
                    type="button"
                    onClick={onSelectAsset ? () => onSelectAsset(id) : undefined}
                    onMouseEnter={() => setHoveredAsset(id)}
                    onMouseLeave={() => setHoveredAsset(null)}
                    aria-pressed={onSelectAsset ? isSelected : undefined}
                    title={onSelectAsset ? `点击筛选${def.name}持仓` : undefined}
                    className={cn(
                      "w-full rounded-xl border px-3 py-2.5 text-left transition-all",
                      isSelected
                        ? "border-[#14161A] bg-white shadow-[0_1px_3px_rgba(15,23,42,0.08)]"
                        : isHovered
                          ? "border-[#CFD5DF] bg-white"
                          : "border-[#EEF0F4] bg-[#FAFBFD] hover:border-[#DCE0E8] hover:bg-white",
                      !onSelectAsset && "cursor-default"
                    )}
                  >
                    <div className="flex items-center gap-2">
                      <div
                        className={cn(
                          "h-2 w-2 shrink-0 rounded-full",
                          id === "cash" ? "border border-[#BFC6D2]" : ""
                        )}
                        style={{ backgroundColor: def.color }}
                      />
                      <span className="truncate text-xs text-[#5A6272]">{def.name}</span>
                      <span className="ml-auto font-mono text-xs font-semibold text-[#14161A]">
                        {formatPercent(percentage)}
                      </span>
                    </div>
                    <p className="privacy-sensitive mt-1 truncate pl-4 font-mono text-[11px] text-[#767E8F]">
                      {formatCurrencyByCode(value, displayCurrency)}
                    </p>
                    <div className="mt-2 h-1 w-full overflow-hidden rounded-full bg-[#EEF0F4]">
                      <div
                        className="h-full rounded-full transition-all duration-300"
                        style={{
                          width: `${Math.min(100, Math.max(0, percentage * 100))}%`,
                          backgroundColor: def.color === "#E9ECEF" ? "#BFC6D2" : def.color,
                        }}
                      />
                    </div>
                  </button>
                )
              })}
            </div>
          )}
        </>
      )}

      <div className="mt-5 rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] p-3.5">
        <div className="flex items-center justify-between">
          <span className="text-xs font-medium text-[#5A6272]">可用资金</span>
          <button
            type="button"
            onClick={() => setShowDetails(!showDetails)}
            className="inline-flex items-center gap-1 font-mono text-sm font-semibold text-[#14161A] transition-colors hover:text-sky-700"
            title="点击查看详情"
          >
            <span className="privacy-sensitive">
              {formatCurrencyByCode(totalFunds.toString(), displayCurrency)}
            </span>
            <ChevronDown
              className={cn(
                "h-3.5 w-3.5 text-[#767E8F] transition-transform duration-200",
                showDetails && "rotate-180"
              )}
            />
          </button>
        </div>

        {showDetails && (
          <div className="mt-2.5 space-y-1.5 border-t border-[#E6E9EF] pt-2.5">
            {availableFunds.map((f) => (
              <div key={f.currency} className="flex items-center justify-between px-1">
                <span className="text-xs text-[#767E8F]">{f.currency}</span>
                <span className="privacy-sensitive font-mono text-xs font-medium text-[#14161A]">
                  {formatCurrencyByCode(f.amount, f.currency)}
                </span>
              </div>
            ))}

            {availableFunds.length === 0 && (
              <div className="px-1">
                <span className="text-xs text-[#9AA2B1]">暂无可用资金</span>
              </div>
            )}
          </div>
        )}

        <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
          <button
            type="button"
            onClick={() => setFundOperation({ type: "transfer_in" })}
            className={FUND_BTN_CLASS}
            title="从外部转入资金"
          >
            <Plus className="h-3.5 w-3.5" />
            转入
          </button>
          <button
            type="button"
            onClick={() => setFundOperation({ type: "transfer_out" })}
            className={FUND_BTN_CLASS}
            title="转出可用资金"
          >
            <ArrowUpRight className="h-3.5 w-3.5" />
            转出
          </button>
          <button
            type="button"
            onClick={() => setFundOperation({ type: "transfer" })}
            className={FUND_BTN_CLASS}
            title="在投资组合之间划转"
          >
            <Repeat2 className="h-3.5 w-3.5" />
            划转
          </button>
          <button
            type="button"
            onClick={() => setFundOperation({ type: "convert" })}
            className={FUND_BTN_CLASS}
            title="兑换持有货币"
          >
            <ArrowLeftRight className="h-3.5 w-3.5" />
            换汇
          </button>
        </div>
      </div>

      {fundOperation && (
        <FundOperationDialog
          type={fundOperation.type}
          portfolios={portfolios}
          availableFunds={availableFunds}
          currentPortfolioId={currentPortfolioId}
          currentCurrency={fundOperation.currency}
          onClose={() => setFundOperation(null)}
          onSuccess={onRefreshFunds}
        />
      )}
    </div>
  )
}
