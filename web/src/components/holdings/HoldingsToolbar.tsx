import { ArrowDown, ArrowUp, ArrowUpDown, RotateCcw, Search, X } from "lucide-react"
import { ASSET_DEFINITIONS, AssetId, type Tag } from "../../types"
import { groupLabel, sortTags } from "../../lib/tagAnalytics"
import { cn, formatCurrencyByCode } from "../../utils"
import { INPUT_COMPACT_CLASS } from "../ui/styles"
import { HoldingsFilterState, HoldingsSortField, PnlFilter, hasActiveHoldingsFilter } from "./query"

interface HoldingsToolbarProps {
  filter: HoldingsFilterState
  onChange: (patch: Partial<HoldingsFilterState>) => void
  onReset: () => void
  totalCount: number
  filteredCount: number
  currencies: string[]
  accountOptions: { id: string; name: string }[]
  assetCounts: Record<AssetId, number>
  tags?: Tag[]
  tagCounts?: Record<string, number>
  untaggedCount?: number
  showAccountFilter?: boolean
  displayCurrency?: string
  filteredSummary?: { totalDisplay: string; allRatesAvailable: boolean }
}

const ASSET_ORDER: AssetId[] = ["stocks", "bonds", "cash", "commodities"]

const SORT_OPTIONS: { value: HoldingsSortField; label: string }[] = [
  { value: "default", label: "默认排序" },
  { value: "value", label: "当前市值" },
  { value: "profit", label: "盈亏金额" },
  { value: "returnRate", label: "收益率" },
  { value: "cost", label: "净投入" },
  { value: "name", label: "代码/名称" },
  { value: "assetId", label: "资产大类" },
]

export default function HoldingsToolbar({
  filter,
  onChange,
  onReset,
  totalCount,
  filteredCount,
  currencies,
  accountOptions,
  assetCounts,
  tags = [],
  tagCounts = {},
  untaggedCount = 0,
  showAccountFilter = true,
  displayCurrency = "CNY",
  filteredSummary,
}: HoldingsToolbarProps) {
  const isFiltered = hasActiveHoldingsFilter(filter)
  const isDefaultSort = filter.sortBy === "default"

  const groupedTagOptions: [string, Tag[]][] = []
  if (tags.length > 0) {
    const map = new Map<string, Tag[]>()
    for (const tg of sortTags(tags)) {
      const grp = tg.groupName || ""
      const list = map.get(grp) ?? []
      list.push(tg)
      map.set(grp, list)
    }
    groupedTagOptions.push(...map.entries())
  }

  const handleToggleSortDir = () => {
    if (isDefaultSort) {
      onChange({ sortBy: "value", sortDir: "desc" })
    } else {
      onChange({ sortDir: filter.sortDir === "desc" ? "asc" : "desc" })
    }
  }

  const pillClass = (active: boolean) =>
    cn(
      "inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full border px-2.5 py-1 text-xs font-medium transition-all",
      active
        ? "border-[#14161A] bg-[#14161A] text-white shadow-[0_1px_2px_rgba(15,23,42,0.12)]"
        : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
    )

  return (
    <div className="space-y-2.5 border-b border-[#EEF0F4] bg-[#FAFBFD]/70 px-4 py-3 sm:px-6">
      {/* Row 1: Search & Sort */}
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[#9AA2B1]"
            aria-hidden="true"
          />
          <input
            type="text"
            aria-label="搜索持仓"
            value={filter.search}
            onChange={(e) => onChange({ search: e.target.value })}
            placeholder="搜索代码、名称、账户、标签..."
            className={cn(INPUT_COMPACT_CLASS, "w-full pl-8", filter.search && "pr-8")}
          />
          {filter.search && (
            <button
              type="button"
              aria-label="清空搜索"
              onClick={() => onChange({ search: "" })}
              className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-[#9AA2B1] transition-colors hover:bg-[#EEF0F4] hover:text-[#14161A]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>

        <div className="flex items-center gap-1.5">
          <select
            aria-label="排序方式"
            value={filter.sortBy}
            onChange={(e) => {
              const nextSort = e.target.value as HoldingsSortField
              onChange({
                sortBy: nextSort,
                sortDir:
                  nextSort === "name" || nextSort === "assetId" ? "asc" : filter.sortDir || "desc",
              })
            }}
            className={cn(INPUT_COMPACT_CLASS, "flex-1 text-xs sm:w-32 sm:flex-none sm:text-xs")}
          >
            {SORT_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            aria-label="切换排序方向"
            title={
              isDefaultSort
                ? "点击按市值降序排序"
                : filter.sortDir === "desc"
                  ? "当前降序，点击切换升序"
                  : "当前升序，点击切换降序"
            }
            onClick={handleToggleSortDir}
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-[#DCE0E8] bg-white text-[#5A6272] transition-colors hover:border-[#BFC6D2] hover:text-[#14161A]"
          >
            {isDefaultSort ? (
              <ArrowUpDown className="h-3.5 w-3.5" />
            ) : filter.sortDir === "desc" ? (
              <ArrowDown className="h-3.5 w-3.5" />
            ) : (
              <ArrowUp className="h-3.5 w-3.5" />
            )}
          </button>
        </div>
      </div>

      {/* Row 2: Asset pills & compact dropdown filters */}
      <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div
          className="no-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5 lg:pb-0"
          role="group"
          aria-label="资产类别筛选"
        >
          <button
            type="button"
            onClick={() => onChange({ assetId: "all" })}
            aria-pressed={filter.assetId === "all"}
            className={pillClass(filter.assetId === "all")}
          >
            全部
            <span className="font-mono text-[10px] opacity-75">{totalCount}</span>
          </button>
          {ASSET_ORDER.map((id) => {
            const count = assetCounts[id] ?? 0
            if (count === 0 && filter.assetId !== id) return null
            return (
              <button
                key={id}
                type="button"
                onClick={() => onChange({ assetId: id })}
                aria-pressed={filter.assetId === id}
                className={pillClass(filter.assetId === id)}
              >
                {ASSET_DEFINITIONS[id].name}
                <span className="font-mono text-[10px] opacity-75">{count}</span>
              </button>
            )
          })}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {tags.length > 0 && (
            <select
              aria-label="筛选标签"
              value={filter.tagId}
              onChange={(e) => onChange({ tagId: e.target.value })}
              className={cn(INPUT_COMPACT_CLASS, "h-8 min-w-26 max-w-44 text-xs sm:text-xs")}
            >
              <option value="all">全部标签</option>
              <option value="__untagged__">未标注 ({untaggedCount})</option>
              {groupedTagOptions.map(([grp, list]) => (
                <optgroup key={grp || "__ungrouped__"} label={groupLabel(grp)}>
                  {list.map((tg) => (
                    <option key={tg.id} value={tg.id}>
                      {tg.name} ({tagCounts[tg.id] ?? 0})
                    </option>
                  ))}
                </optgroup>
              ))}
            </select>
          )}

          {currencies.length > 1 && (
            <select
              aria-label="筛选币种"
              value={filter.currency}
              onChange={(e) => onChange({ currency: e.target.value })}
              className={cn(INPUT_COMPACT_CLASS, "h-8 min-w-22 text-xs sm:text-xs")}
            >
              <option value="all">全部币种</option>
              {currencies.map((cur) => (
                <option key={cur} value={cur}>
                  {cur}
                </option>
              ))}
            </select>
          )}

          {showAccountFilter && accountOptions.length > 1 && (
            <select
              aria-label="筛选账户"
              value={filter.accountId}
              onChange={(e) => onChange({ accountId: e.target.value })}
              className={cn(INPUT_COMPACT_CLASS, "h-8 min-w-24 max-w-44 text-xs sm:text-xs")}
            >
              <option value="all">全部账户</option>
              {accountOptions.map((acc) => (
                <option key={acc.id} value={acc.id}>
                  {acc.name}
                </option>
              ))}
            </select>
          )}

          <select
            aria-label="筛选盈亏"
            value={filter.pnlFilter}
            onChange={(e) => onChange({ pnlFilter: e.target.value as PnlFilter })}
            className={cn(INPUT_COMPACT_CLASS, "h-8 min-w-22 text-xs sm:text-xs")}
          >
            <option value="all">全部盈亏</option>
            <option value="profit">仅盈利</option>
            <option value="loss">仅亏损</option>
          </select>
        </div>
      </div>

      {/* Row 3: Active filter status */}
      {isFiltered && (
        <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-xs text-[#5A6272]">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span>
              筛选结果 <span className="font-mono font-medium text-[#14161A]">{filteredCount}</span>{" "}
              / <span className="font-mono">{totalCount}</span> 项
            </span>
            {filteredSummary?.allRatesAvailable && filteredCount > 0 && (
              <span>
                小计{" "}
                <span className="privacy-sensitive font-mono font-medium text-[#14161A]">
                  {formatCurrencyByCode(filteredSummary.totalDisplay, displayCurrency)}
                </span>
              </span>
            )}
          </div>
          <button
            type="button"
            onClick={onReset}
            className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium text-[#4B5262] transition-colors hover:bg-[#EEF0F4] hover:text-[#14161A]"
          >
            <RotateCcw className="h-3 w-3" />
            重置筛选
          </button>
        </div>
      )}
    </div>
  )
}
