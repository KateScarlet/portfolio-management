import { useMemo, useState } from "react"
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts"
import { AlertTriangle, Settings2, Tag as TagIcon, Target } from "lucide-react"
import type { ColorScheme, Tag, TagSummaryItem, TagUntaggedSummary } from "../../types"
import type { PortfolioTagBreakdown } from "../../lib/tagAnalytics"
import { groupLabel } from "../../lib/tagAnalytics"
import { cn, formatCurrencyByCode, formatPercent, getProfitColor, toDecimal } from "../../utils"
import { BADGE_NEUTRAL, CARD_CLASS } from "../ui/styles"

interface BaseProps {
  variant: "compact" | "full"
  displayCurrency: string
  colorScheme: ColorScheme
}

interface CompactProps extends BaseProps {
  variant: "compact"
  breakdown: PortfolioTagBreakdown
  tags: Tag[]
  activeTagFilter?: string
  onSelectTag?: (tagId: string) => void
  onManageTags?: (initialTab?: "tags" | "targets") => void
}

interface FullProps extends BaseProps {
  variant: "full"
  holdingsTotal: string
  items: TagSummaryItem[]
  untagged?: TagUntaggedSummary
  groupUntagged?: Record<string, TagUntaggedSummary>
}

export type TagBreakdownViewProps = CompactProps | FullProps

const UNTAGGED_COLOR = "#CBD5E1"

export default function TagBreakdownView(props: TagBreakdownViewProps) {
  const { variant, displayCurrency, colorScheme } = props
  const [selectedGroup, setSelectedGroup] = useState<string>("__all__")
  const [hoveredId, setHoveredId] = useState<string | null>(null)

  const groups = useMemo(() => {
    if (props.variant === "compact") return props.breakdown.groups
    const set = new Set<string>()
    for (const item of props.items) {
      set.add(item.tag.groupName || "")
    }
    return Array.from(set).sort((a, b) => {
      if (a === "" && b !== "") return 1
      if (a !== "" && b === "") return -1
      return a.localeCompare(b, "zh-CN")
    })
  }, [props])

  const effectiveGroup =
    selectedGroup === "__all__" || groups.includes(selectedGroup) ? selectedGroup : "__all__"

  const visibleItems = useMemo(() => {
    const raw = props.variant === "compact" ? props.breakdown.items : props.items
    if (effectiveGroup === "__all__") return raw
    return raw.filter((item) => (item.tag.groupName || "") === effectiveGroup)
  }, [props, effectiveGroup])

  const activeUntagged = useMemo<TagUntaggedSummary | null>(() => {
    if (props.variant === "compact") {
      return effectiveGroup === "__all__"
        ? props.breakdown.untagged
        : (props.breakdown.groupUntagged[effectiveGroup] ?? null)
    }
    if (effectiveGroup === "__all__") {
      return props.untagged ?? null
    }
    return props.groupUntagged?.[effectiveGroup] ?? null
  }, [props, effectiveGroup])

  const holdingsTotal =
    props.variant === "compact" ? props.breakdown.holdingsTotal : props.holdingsTotal
  const holdingsTotalD = toDecimal(holdingsTotal)

  const chartData = useMemo(() => {
    const rows = visibleItems
      .filter((i) => toDecimal(i.value).gt(0))
      .map((i) => ({
        id: i.tag.id,
        name:
          effectiveGroup === "__all__" && i.tag.groupName
            ? `${i.tag.groupName}:${i.tag.name}`
            : i.tag.name,
        value: toDecimal(i.value).toNumber(),
        color: i.tag.color || "#4F46E5",
      }))
    // Avoid overlapping donut totals when viewing across multiple groups simultaneously
    if (effectiveGroup !== "__all__" && activeUntagged && toDecimal(activeUntagged.value).gt(0)) {
      rows.push({
        id: "__untagged__",
        name: "未标注",
        value: toDecimal(activeUntagged.value).toNumber(),
        color: UNTAGGED_COLOR,
      })
    }
    return rows
  }, [visibleItems, effectiveGroup, activeUntagged])

  const isMultiGroupAllView = effectiveGroup === "__all__" && groups.length > 1
  const hoveredRow = hoveredId ? chartData.find((r) => r.id === hoveredId) : null

  const groupPillClass = (active: boolean) =>
    cn(
      "inline-flex shrink-0 items-center whitespace-nowrap rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors",
      active
        ? "border-[#14161A] bg-[#14161A] text-white"
        : "border-[#E6E9EF] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
    )

  if (variant === "compact") {
    const { tags, activeTagFilter = "all", onSelectTag, onManageTags, breakdown } = props
    if (tags.length === 0) {
      return (
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed border-[#DCE0E8] bg-[#FAFBFD] px-4 py-8 text-center">
          <TagIcon className="h-6 w-6 text-[#9AA2B1]" strokeWidth={1.5} />
          <p className="mt-2.5 text-sm font-medium text-[#374151]">尚未创建自定义标签</p>
          <p className="mt-1 text-xs text-[#767E8F]">
            可按地区、行业、策略等维度创建标签，查看分布与目标偏离度
          </p>
          {onManageTags && (
            <button
              type="button"
              onClick={() => onManageTags("tags")}
              className="mt-4 inline-flex h-8 items-center gap-1.5 rounded-lg bg-[#14161A] px-3 text-xs font-medium text-white transition-colors hover:bg-[#2A2E37]"
            >
              <TagIcon className="h-3.5 w-3.5" />
              创建标签
            </button>
          )}
        </div>
      )
    }

    const activeTargetSum =
      effectiveGroup !== "__all__" ? (breakdown.groupTargetSums[effectiveGroup] ?? 0) : 0

    return (
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div
            className="no-scrollbar flex items-center gap-1.5 overflow-x-auto"
            role="group"
            aria-label="标签分组维度"
          >
            <button
              type="button"
              onClick={() => setSelectedGroup("__all__")}
              aria-pressed={effectiveGroup === "__all__"}
              className={groupPillClass(effectiveGroup === "__all__")}
            >
              全部
            </button>
            {groups.map((grp) => (
              <button
                key={grp || "__ungrouped__"}
                type="button"
                onClick={() => setSelectedGroup(grp)}
                aria-pressed={effectiveGroup === grp}
                className={groupPillClass(effectiveGroup === grp)}
              >
                {groupLabel(grp)}
              </button>
            ))}
          </div>

          {onManageTags && (
            <div className="flex shrink-0 items-center gap-1">
              <button
                type="button"
                onClick={() => onManageTags("targets")}
                className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#E6E9EF] bg-white px-2 text-[11px] font-medium text-[#4B5262] transition-colors hover:border-[#BFC6D2] hover:text-[#14161A]"
              >
                <Target className="h-3 w-3" />
                目标占比
              </button>
              <button
                type="button"
                onClick={() => onManageTags("tags")}
                className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#E6E9EF] bg-white px-2 text-[11px] font-medium text-[#4B5262] transition-colors hover:border-[#BFC6D2] hover:text-[#14161A]"
              >
                <Settings2 className="h-3 w-3" />
                管理
              </button>
            </div>
          )}
        </div>

        {!isMultiGroupAllView && (
          <div className="relative flex h-44 w-full justify-center">
            {chartData.length > 0 ? (
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={chartData}
                    cx="50%"
                    cy="50%"
                    innerRadius="58%"
                    outerRadius="82%"
                    cornerRadius={3}
                    paddingAngle={2}
                    dataKey="value"
                    stroke="none"
                    onMouseEnter={(_, idx) => setHoveredId(chartData[idx]?.id ?? null)}
                    onMouseLeave={() => setHoveredId(null)}
                  >
                    {chartData.map((entry) => (
                      <Cell
                        key={entry.id}
                        fill={entry.color}
                        fillOpacity={hoveredId && hoveredId !== entry.id ? 0.35 : 1}
                        style={{
                          transition: "fill-opacity 180ms ease",
                          cursor: onSelectTag ? "pointer" : "default",
                        }}
                        onClick={onSelectTag ? () => onSelectTag(entry.id) : undefined}
                      />
                    ))}
                  </Pie>
                  <Tooltip
                    wrapperStyle={{ zIndex: 10 }}
                    content={({ active, payload }) => {
                      if (!active || !payload?.length) return null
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
              <div className="flex flex-col items-center justify-center">
                <div className="flex h-32 w-32 flex-col items-center justify-center rounded-full border-12 border-[#F1F3F6]">
                  <p className="font-mono text-sm font-medium text-[#9AA2B1]">暂无持仓</p>
                </div>
              </div>
            )}
            {chartData.length > 0 && (
              <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-3 text-center">
                {hoveredRow ? (
                  <>
                    <p className="font-mono text-lg font-semibold text-[#14161A]">
                      {formatPercent(
                        holdingsTotalD.gt(0)
                          ? toDecimal(hoveredRow.value).div(holdingsTotalD).toNumber()
                          : 0
                      )}
                    </p>
                    <p className="max-w-24 truncate text-[11px] font-medium text-[#5A6272]">
                      {hoveredRow.name}
                    </p>
                  </>
                ) : (
                  <>
                    <p className="font-mono text-sm font-semibold text-[#14161A]">
                      {effectiveGroup === "__all__" ? "标签占比" : groupLabel(effectiveGroup)}
                    </p>
                    <p className="mt-0.5 text-[10px] text-[#9AA2B1]">
                      {effectiveGroup !== "__all__" && activeTargetSum > 0
                        ? `目标合计 ${activeTargetSum.toFixed(0)}%`
                        : "按持仓市值"}
                    </p>
                  </>
                )}
              </div>
            )}
          </div>
        )}

        {isMultiGroupAllView && (
          <p className="rounded-lg bg-[#FAFBFD] px-3 py-1.5 text-[11px] text-[#767E8F]">
            当前包含多个分组维度，单个持仓可能同时归属多个维度；切换具体分组可查看不重叠的占比环图。
          </p>
        )}

        <div className="scrollbar-thin max-h-64 space-y-2 overflow-y-auto pr-0.5">
          {visibleItems.map((item) => {
            const p = item as PortfolioTagBreakdown["items"][number]
            const profitD = toDecimal(p.profit)
            const isPositive = profitD.gte(0)
            const isSelected = activeTagFilter === p.tag.id
            const showLabel =
              effectiveGroup === "__all__" && p.tag.groupName
                ? `${p.tag.groupName}:${p.tag.name}`
                : p.tag.name

            return (
              <button
                key={p.tag.id}
                type="button"
                onClick={onSelectTag ? () => onSelectTag(p.tag.id) : undefined}
                onMouseEnter={() => setHoveredId(p.tag.id)}
                onMouseLeave={() => setHoveredId(null)}
                aria-pressed={onSelectTag ? isSelected : undefined}
                className={cn(
                  "w-full rounded-xl border px-3 py-2 text-left transition-all",
                  isSelected
                    ? "border-[#14161A] bg-white shadow-[0_1px_3px_rgba(15,23,42,0.08)]"
                    : "border-[#EEF0F4] bg-[#FAFBFD] hover:border-[#DCE0E8] hover:bg-white",
                  !onSelectTag && "cursor-default"
                )}
              >
                <div className="flex items-center gap-2">
                  <span
                    className="h-2.5 w-2.5 shrink-0 rounded-full ring-1 ring-black/10"
                    style={{ backgroundColor: p.tag.color || "#4F46E5" }}
                  />
                  <span className="truncate text-xs font-medium text-[#14161A]">{showLabel}</span>
                  <span className="ml-auto shrink-0 font-mono text-xs font-semibold text-[#14161A]">
                    {formatPercent(p.weight)}
                  </span>
                </div>

                <div className="mt-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 pl-4 text-[11px]">
                  <span className="privacy-sensitive font-mono text-[#767E8F]">
                    {formatCurrencyByCode(p.value, displayCurrency)}
                  </span>
                  <span className={cn("font-mono", getProfitColor(isPositive, colorScheme))}>
                    {p.returnRate !== null
                      ? `${isPositive ? "+" : ""}${formatPercent(p.returnRate)}`
                      : "—"}
                  </span>
                </div>

                {p.targetPct !== null && p.driftPct !== null && (
                  <div className="mt-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 pl-4 text-[10px]">
                    <span className="text-[#767E8F]">
                      目标 {p.targetPct.toFixed(1)}% ·{" "}
                      <span
                        className={cn(
                          "font-mono font-medium",
                          p.isDrifted ? "text-amber-600" : "text-[#5A6272]"
                        )}
                      >
                        {p.driftPct > 0 ? "+" : ""}
                        {p.driftPct.toFixed(1)}pp
                      </span>
                    </span>
                    {p.isDrifted && p.deltaValue && (
                      <span className="privacy-sensitive inline-flex items-center gap-0.5 font-mono font-medium text-amber-700">
                        <AlertTriangle className="h-2.5 w-2.5" />
                        {toDecimal(p.deltaValue).gt(0) ? "增配 " : "减配 "}
                        {formatCurrencyByCode(
                          toDecimal(p.deltaValue).abs().toString(),
                          displayCurrency
                        )}
                      </span>
                    )}
                  </div>
                )}

                <div className="relative mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-[#EEF0F4]">
                  <div
                    className="h-full rounded-full transition-all duration-300"
                    style={{
                      width: `${Math.min(100, Math.max(0, p.weight * 100))}%`,
                      backgroundColor: p.tag.color || "#4F46E5",
                    }}
                  />
                  {p.targetPct !== null && (
                    <span
                      aria-hidden="true"
                      className="absolute inset-y-0 w-0.5 bg-[#14161A]/75"
                      style={{ left: `${Math.min(100, Math.max(0, p.targetPct))}%` }}
                    />
                  )}
                </div>
              </button>
            )
          })}

          {activeUntagged && activeUntagged.holdingCount > 0 && (
            <button
              type="button"
              onClick={onSelectTag ? () => onSelectTag("__untagged__") : undefined}
              aria-pressed={onSelectTag ? activeTagFilter === "__untagged__" : undefined}
              className={cn(
                "w-full rounded-xl border border-dashed px-3 py-2 text-left transition-all",
                activeTagFilter === "__untagged__"
                  ? "border-[#14161A] bg-white"
                  : "border-[#DCE0E8] bg-[#FAFBFD] hover:border-[#BFC6D2] hover:bg-white",
                !onSelectTag && "cursor-default"
              )}
            >
              <div className="flex items-center gap-2">
                <span
                  className="h-2.5 w-2.5 shrink-0 rounded-full"
                  style={{ backgroundColor: UNTAGGED_COLOR }}
                />
                <span className="truncate text-xs text-[#5A6272]">
                  {effectiveGroup === "__all__"
                    ? "未标注"
                    : `未标注（${groupLabel(effectiveGroup)}）`}
                </span>
                <span className="ml-auto font-mono text-xs font-medium text-[#5A6272]">
                  {formatPercent(activeUntagged.weight)}
                </span>
              </div>
              <p className="privacy-sensitive mt-0.5 pl-4 font-mono text-[11px] text-[#9AA2B1]">
                {formatCurrencyByCode(activeUntagged.value, displayCurrency)} ·{" "}
                {activeUntagged.holdingCount} 项持仓
              </p>
            </button>
          )}
        </div>
      </div>
    )
  }

  // Full variant for SummaryDashboard (strictly NO <h4> tags!)
  const positiveClass = colorScheme === "green-up" ? "text-emerald-600" : "text-red-600"
  const negativeClass = colorScheme === "green-up" ? "text-red-600" : "text-emerald-600"
  const pnlClass = (v: number) => {
    if (v > 0) return positiveClass
    if (v < 0) return negativeClass
    return "text-[#767E8F]"
  }

  return (
    <section className={cn(CARD_CLASS, "mt-4 overflow-hidden")}>
      <div className="flex flex-col gap-3 border-b border-[#EEF0F4] px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <div className="flex items-center gap-2">
          <TagIcon size={17} className="text-[#767E8F]" />
          <h3 className="text-sm font-semibold text-[#14161A]">标签分布与盈亏透视</h3>
          <span className={cn(BADGE_NEUTRAL, "rounded-full px-2 py-0.5 text-[11px]")}>
            {visibleItems.length} 个标签
          </span>
        </div>

        <div
          className="no-scrollbar flex items-center gap-1.5 overflow-x-auto"
          role="group"
          aria-label="全局标签分组筛选"
        >
          <button
            type="button"
            onClick={() => setSelectedGroup("__all__")}
            aria-pressed={effectiveGroup === "__all__"}
            className={groupPillClass(effectiveGroup === "__all__")}
          >
            全部
          </button>
          {groups.map((grp) => (
            <button
              key={grp || "__ungrouped__"}
              type="button"
              onClick={() => setSelectedGroup(grp)}
              aria-pressed={effectiveGroup === grp}
              className={groupPillClass(effectiveGroup === grp)}
            >
              {groupLabel(grp)}
            </button>
          ))}
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead className="border-b border-[#EEF0F4] bg-[#FAFBFD] text-[11px] font-semibold text-[#767E8F]">
            <tr>
              <th className="px-4 py-2.5 sm:px-6">标签</th>
              <th className="px-3 py-2.5">分组</th>
              <th className="px-3 py-2.5 text-right">持仓数</th>
              <th className="px-3 py-2.5 text-right">市值</th>
              <th className="px-3 py-2.5 text-right">占持仓比</th>
              <th className="px-3 py-2.5 text-right">净投入</th>
              <th className="px-3 py-2.5 text-right">盈亏</th>
              <th className="px-4 py-2.5 text-right sm:px-6">收益率</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F1F3F6] bg-white">
            {visibleItems.map((item) => {
              const profitCmp = toDecimal(item.profit).comparedTo(0)
              return (
                <tr key={item.tag.id} className="transition-colors hover:bg-[#FAFBFD]">
                  <td className="px-4 py-3 sm:px-6">
                    <div className="flex items-center gap-2">
                      <span
                        className="h-2.5 w-2.5 shrink-0 rounded-full ring-1 ring-black/10"
                        style={{ backgroundColor: item.tag.color || "#4F46E5" }}
                      />
                      <span className="font-medium text-[#14161A]">{item.tag.name}</span>
                    </div>
                  </td>
                  <td className="px-3 py-3 text-[#767E8F]">{groupLabel(item.tag.groupName)}</td>
                  <td className="px-3 py-3 text-right font-mono text-[#5A6272]">
                    {item.holdingCount}
                  </td>
                  <td className="privacy-sensitive px-3 py-3 text-right font-mono font-medium text-[#14161A]">
                    {formatCurrencyByCode(item.value, displayCurrency)}
                  </td>
                  <td className="px-3 py-3 text-right font-mono text-[#374151]">
                    <div className="inline-flex items-center justify-end gap-2">
                      <span className="hidden h-1.5 w-14 overflow-hidden rounded-full bg-[#EEF0F4] sm:inline-block">
                        <span
                          className="block h-full rounded-full"
                          style={{
                            width: `${Math.min(100, Math.max(0, item.weight * 100))}%`,
                            backgroundColor: item.tag.color || "#4F46E5",
                          }}
                        />
                      </span>
                      <span>{(item.weight * 100).toFixed(1)}%</span>
                    </div>
                  </td>
                  <td className="privacy-sensitive px-3 py-3 text-right font-mono text-[#5A6272]">
                    {formatCurrencyByCode(item.cost, displayCurrency)}
                  </td>
                  <td
                    className={cn(
                      "privacy-sensitive px-3 py-3 text-right font-mono font-medium",
                      pnlClass(profitCmp)
                    )}
                  >
                    {profitCmp > 0 ? "+" : ""}
                    {formatCurrencyByCode(item.profit, displayCurrency)}
                  </td>
                  <td
                    className={cn(
                      "px-4 py-3 text-right font-mono font-medium sm:px-6",
                      pnlClass(item.returnRate ?? 0)
                    )}
                  >
                    {item.returnRate === null
                      ? "—"
                      : `${item.returnRate > 0 ? "+" : ""}${(item.returnRate * 100).toFixed(2)}%`}
                  </td>
                </tr>
              )
            })}
            {activeUntagged && activeUntagged.holdingCount > 0 && (
              <tr className="bg-[#FAFBFD]/60 text-[#5A6272]">
                <td className="px-4 py-3 sm:px-6">
                  <div className="flex items-center gap-2">
                    <span
                      className="h-2.5 w-2.5 shrink-0 rounded-full"
                      style={{ backgroundColor: UNTAGGED_COLOR }}
                    />
                    <span>
                      {effectiveGroup === "__all__"
                        ? "未标注"
                        : `未标注（${groupLabel(effectiveGroup)}）`}
                    </span>
                  </div>
                </td>
                <td className="px-3 py-3 text-[#9AA2B1]">—</td>
                <td className="px-3 py-3 text-right font-mono">{activeUntagged.holdingCount}</td>
                <td className="privacy-sensitive px-3 py-3 text-right font-mono">
                  {formatCurrencyByCode(activeUntagged.value, displayCurrency)}
                </td>
                <td className="px-3 py-3 text-right font-mono">
                  {(activeUntagged.weight * 100).toFixed(1)}%
                </td>
                <td className="privacy-sensitive px-3 py-3 text-right font-mono">
                  {formatCurrencyByCode(activeUntagged.cost, displayCurrency)}
                </td>
                <td
                  className={cn(
                    "privacy-sensitive px-3 py-3 text-right font-mono",
                    pnlClass(toDecimal(activeUntagged.profit).comparedTo(0))
                  )}
                >
                  {toDecimal(activeUntagged.profit).gt(0) ? "+" : ""}
                  {formatCurrencyByCode(activeUntagged.profit, displayCurrency)}
                </td>
                <td
                  className={cn(
                    "px-4 py-3 text-right font-mono sm:px-6",
                    pnlClass(activeUntagged.returnRate ?? 0)
                  )}
                >
                  {activeUntagged.returnRate === null
                    ? "—"
                    : `${activeUntagged.returnRate > 0 ? "+" : ""}${(activeUntagged.returnRate * 100).toFixed(2)}%`}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  )
}
