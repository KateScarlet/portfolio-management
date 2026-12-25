import React from "react"
import type Decimal from "decimal.js"
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronDown, ChevronRight } from "lucide-react"
import {
  ASSET_DEFINITIONS,
  type ColorScheme,
  type Dividend,
  type Holding,
  type HoldingLot,
  type MergedHolding,
} from "../../types"
import {
  cn,
  formatCurrencyByCode,
  formatPercent,
  formatPrice,
  formatShares,
  toDecimal,
} from "../../utils"
import AssetIcon from "../AssetIcon"
import TagBadge from "../tags/TagBadge"
import {
  BADGE_CURRENCY,
  BADGE_NEUTRAL,
  BTN_SECONDARY,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "../ui/styles"
import HoldingActions from "./HoldingActions"
import HoldingExpandedDetail from "./HoldingExpandedDetail"
import HoldingValuationEditor from "./HoldingValuationEditor"
import { computeHoldingDisplay } from "./display"
import type { HoldingsFilterState, HoldingsSortField } from "./query"
import type { LotGroup } from "./utils"

interface HoldingsTableProps {
  totalHoldingsCount: number
  filteredHoldings: MergedHolding[]
  filter: HoldingsFilterState
  onHeaderSort: (field: HoldingsSortField) => void
  onResetFilter: () => void
  colorScheme: ColorScheme
  displayCurrency: string
  exchangeRates: Record<string, string>
  portfolioTotalD: Decimal
  expandedId: string | null
  onToggleExpand: (id: string) => void
  lotGroupsByHolding: Map<string, LotGroup[]>
  collapsedAccounts: Set<string>
  onToggleAccount: (groupKey: string) => void
  editingValueId: string | null
  editingValueHoldingId: string | null
  tempEditValue: string
  onStartEditValue: (h: MergedHolding) => void
  onEditingHoldingIdChange: (holdingId: string, nextValue: string) => void
  onTempEditValueChange: (value: string) => void
  onSaveEditValue: (h: MergedHolding) => void
  onCancelEditValue: () => void
  editingLotId: string | null
  onStartEditLot: (lotId: string) => void
  onCancelEditLot: () => void
  onSaveLot: (
    targetHoldingId: string,
    holding: Holding,
    lotId: string,
    updatedFields: Partial<HoldingLot>
  ) => Promise<boolean>
  onRequestDeleteLot: (holdingId: string, holding: Holding, lotId: string) => void
  expandedDividends: Dividend[]
  onEditDividend: (dividend: Dividend) => void
  onDeleteDividend: (dividend: Dividend) => void
  showToast: (message: string, type: "success" | "error") => void
  apiAccountIds: Set<string>
  isHoldingAllAPIManaged: (h: MergedHolding) => boolean
  canMoveHoldings: boolean
  canReassignPortfolio: boolean
  onBuy: (h: MergedHolding) => void
  onSell: (h: MergedHolding) => void
  onDividend: (h: MergedHolding) => void
  onEditCost: (h: MergedHolding) => void
  onEditTags?: (h: MergedHolding) => void
  onSelectTag?: (tagId: string) => void
  onMove: (h: MergedHolding) => void
  onHide?: (h: MergedHolding) => void
  onDelete: (h: MergedHolding) => void
}

export default function HoldingsTable({
  totalHoldingsCount,
  filteredHoldings,
  filter,
  onHeaderSort,
  onResetFilter,
  colorScheme,
  displayCurrency,
  exchangeRates,
  portfolioTotalD,
  expandedId,
  onToggleExpand,
  lotGroupsByHolding,
  collapsedAccounts,
  onToggleAccount,
  editingValueId,
  editingValueHoldingId,
  tempEditValue,
  onStartEditValue,
  onEditingHoldingIdChange,
  onTempEditValueChange,
  onSaveEditValue,
  onCancelEditValue,
  editingLotId,
  onStartEditLot,
  onCancelEditLot,
  onSaveLot,
  onRequestDeleteLot,
  expandedDividends,
  onEditDividend,
  onDeleteDividend,
  showToast,
  apiAccountIds,
  isHoldingAllAPIManaged,
  canMoveHoldings,
  canReassignPortfolio,
  onBuy,
  onSell,
  onDividend,
  onEditCost,
  onEditTags,
  onSelectTag,
  onMove,
  onHide,
  onDelete,
}: HoldingsTableProps) {
  const renderSortHeader = (field: HoldingsSortField, label: string, alignRight = false) => {
    const active = filter.sortBy === field
    const ariaSort: "ascending" | "descending" | "none" = active
      ? filter.sortDir === "asc"
        ? "ascending"
        : "descending"
      : "none"
    return (
      <th className={cn("px-6 py-3", alignRight && "text-right")} aria-sort={ariaSort}>
        <button
          type="button"
          onClick={() => onHeaderSort(field)}
          className={cn(
            "inline-flex items-center gap-1 whitespace-nowrap font-semibold transition-colors hover:text-[#14161A]",
            alignRight && "flex-row-reverse",
            active && "text-[#14161A]"
          )}
        >
          <span>{label}</span>
          {active ? (
            filter.sortDir === "asc" ? (
              <ArrowUp className="h-3 w-3 shrink-0" aria-hidden="true" />
            ) : (
              <ArrowDown className="h-3 w-3 shrink-0" aria-hidden="true" />
            )
          ) : (
            <ArrowUpDown className="h-3 w-3 shrink-0 opacity-35" aria-hidden="true" />
          )}
        </button>
      </th>
    )
  }

  return (
    <div className="grow overflow-x-auto">
      <table className="w-full text-left">
        <thead className={TABLE_HEAD_CLASS}>
          <tr>
            {renderSortHeader("assetId", "资产大类")}
            {renderSortHeader("name", "代码/名称")}
            <th className="px-6 py-3 text-right">净值 & 份额</th>
            {renderSortHeader("cost", "净投入", true)}
            {renderSortHeader("profit", "盈亏", true)}
            {renderSortHeader("value", "当前总市值", true)}
            <th className="px-6 py-3 text-right">操作</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[#F1F3F6] bg-white text-[#14161A]">
          {totalHoldingsCount === 0 ? (
            <tr>
              <td colSpan={7} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                暂无资产明细，请在上方点击“录入资产”开始构建组合。
              </td>
            </tr>
          ) : filteredHoldings.length === 0 ? (
            <tr>
              <td colSpan={7} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                <p>没有符合筛选条件的持仓</p>
                <button
                  type="button"
                  onClick={onResetFilter}
                  className={cn(BTN_SECONDARY, "mt-3 h-8 px-3 text-xs")}
                >
                  重置筛选
                </button>
              </td>
            </tr>
          ) : (
            filteredHoldings.map((h) => {
              const def = ASSET_DEFINITIONS[h.assetId]
              const isExpanded = expandedId === h.id
              const metrics = computeHoldingDisplay(
                h,
                colorScheme,
                displayCurrency,
                exchangeRates,
                portfolioTotalD
              )
              const allAPIManaged = isHoldingAllAPIManaged(h)

              return (
                <React.Fragment key={h.id}>
                  <tr
                    className={cn(TABLE_ROW_CLASS, "group cursor-pointer")}
                    onClick={() => onToggleExpand(h.id)}
                  >
                    <td className="px-6 py-4">
                      <div className="flex items-center gap-2.5">
                        {isExpanded ? (
                          <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[#767E8F]" />
                        ) : (
                          <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#BFC6D2] transition-colors group-hover:text-[#767E8F]" />
                        )}
                        <AssetIcon assetId={h.assetId} />
                        <p className="whitespace-nowrap text-sm font-medium text-[#14161A]">
                          {def.name}
                        </p>
                      </div>
                    </td>
                    <td className="px-6 py-4">
                      {h.symbol ? (
                        <div>
                          <p className="flex items-center gap-2 font-mono text-sm font-medium text-[#14161A]">
                            {h.symbol}
                            {h.lots && h.lots.length > 0 && (
                              <span className={cn(BADGE_NEUTRAL, "font-sans text-[10px]")}>
                                {h.lots.length} 笔
                              </span>
                            )}
                          </p>
                          <div className="mt-1 flex items-center gap-1.5">
                            <p
                              className="max-w-37.5 truncate text-[11px] text-[#767E8F]"
                              title={h.name}
                            >
                              {h.name}
                            </p>
                            <span className={BADGE_CURRENCY}>{metrics.currency}</span>
                          </div>
                        </div>
                      ) : (
                        <div className="flex items-center gap-2">
                          <p className="text-sm font-medium text-[#14161A]">
                            {h.name || "手工资产"}
                          </p>
                          {h.lots && h.lots.length > 0 && (
                            <span className={cn(BADGE_NEUTRAL, "text-[10px]")}>
                              {h.lots.length} 笔
                            </span>
                          )}
                          <span className={BADGE_CURRENCY}>{metrics.currency}</span>
                        </div>
                      )}
                      {h.tags && h.tags.length > 0 && (
                        <div className="mt-1.5 flex max-w-60 flex-wrap gap-1">
                          {h.tags.map((tg) => (
                            <TagBadge
                              key={tg.id}
                              tag={tg}
                              onClick={onSelectTag ? () => onSelectTag(tg.id) : undefined}
                            />
                          ))}
                        </div>
                      )}
                    </td>
                    <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                      {h.symbol ? (
                        <div>
                          <p>{formatPrice(h.price, metrics.currency)}</p>
                          <p className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</p>
                        </div>
                      ) : toDecimal(h.shares).isPositive() ? (
                        <div>
                          <p>
                            {formatPrice(
                              toDecimal(h.value).div(h.shares).toString(),
                              metrics.currency
                            )}
                          </p>
                          <p className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</p>
                        </div>
                      ) : (
                        <span className="text-xs text-[#9AA2B1]">-</span>
                      )}
                    </td>
                    <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                      {!metrics.hasCost && !metrics.hasDividends ? (
                        <span className="text-xs text-[#9AA2B1]">-</span>
                      ) : (
                        <div>
                          <p className="privacy-sensitive">
                            {metrics.hasCost ? formatCurrencyByCode(h.cost, metrics.currency) : "-"}
                          </p>
                          {metrics.hasDividends && (
                            <p className="text-[11px] text-amber-700">
                              累计分红{" "}
                              <span className="privacy-sensitive">
                                {formatCurrencyByCode(h.totalDividends || "0", metrics.currency)}
                              </span>
                            </p>
                          )}
                        </div>
                      )}
                    </td>
                    <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                      {!metrics.hasFiniteNumbers ? (
                        <span className="text-xs text-[#9AA2B1]">-</span>
                      ) : (
                        <div>
                          <p className={cn("privacy-sensitive font-medium", metrics.profitColor)}>
                            {metrics.isPositive ? "+" : ""}
                            {formatCurrencyByCode(metrics.profit.toString(), metrics.currency)}
                          </p>
                          {metrics.cost.isPositive() ? (
                            <p className={cn("text-[11px]", metrics.profitColor)}>
                              {metrics.isPositive ? "+" : ""}
                              {formatPercent(metrics.profit.div(metrics.cost).toNumber())}
                            </p>
                          ) : metrics.hasActivity ? (
                            <p className="text-[11px] text-emerald-600">
                              已回本
                              {metrics.cost.isNegative() ? (
                                <span className="privacy-sensitive">
                                  {" · 净回收 "}
                                  {formatCurrencyByCode(
                                    metrics.cost.abs().toString(),
                                    metrics.currency
                                  )}
                                </span>
                              ) : (
                                ""
                              )}
                            </p>
                          ) : (
                            <p className="text-[11px] text-[#9AA2B1]">-</p>
                          )}
                        </div>
                      )}
                    </td>
                    <td
                      className="px-6 py-4 text-right font-mono text-sm font-semibold text-[#14161A]"
                      onClick={(e) => e.stopPropagation()}
                    >
                      {editingValueId === h.id ? (
                        <HoldingValuationEditor
                          holding={h}
                          editingHoldingId={editingValueHoldingId}
                          value={tempEditValue}
                          onHoldingIdChange={onEditingHoldingIdChange}
                          onValueChange={onTempEditValueChange}
                          onSave={() => onSaveEditValue(h)}
                          onCancel={onCancelEditValue}
                        />
                      ) : (
                        <div>
                          <p className="privacy-sensitive">
                            {formatCurrencyByCode(h.value, metrics.currency)}
                          </p>
                          {metrics.weightPct !== null && (
                            <p className="text-[11px] font-normal text-[#9AA2B1]">
                              占比 {metrics.weightPct.toFixed(1)}%
                            </p>
                          )}
                        </div>
                      )}
                    </td>
                    <td
                      className="whitespace-nowrap px-6 py-4 text-right"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <HoldingActions
                        holding={h}
                        variant="table"
                        isAllAPIManaged={allAPIManaged}
                        canMoveHoldings={canMoveHoldings}
                        canReassignPortfolio={canReassignPortfolio}
                        onBuy={onBuy}
                        onStartEditValue={onStartEditValue}
                        onSell={onSell}
                        onDividend={onDividend}
                        onEditCost={onEditCost}
                        onEditTags={onEditTags}
                        onMove={onMove}
                        onHide={onHide}
                        onDelete={onDelete}
                      />
                    </td>
                  </tr>

                  {isExpanded && (
                    <HoldingExpandedDetail
                      holding={h}
                      groups={lotGroupsByHolding.get(h.id) || []}
                      collapsedAccounts={collapsedAccounts}
                      onToggleAccount={onToggleAccount}
                      editingLotId={editingLotId}
                      onStartEditLot={onStartEditLot}
                      onCancelEditLot={onCancelEditLot}
                      onSaveLot={onSaveLot}
                      onRequestDeleteLot={onRequestDeleteLot}
                      dividends={expandedDividends}
                      onEditDividend={onEditDividend}
                      onDeleteDividend={onDeleteDividend}
                      showToast={showToast}
                      readOnly={allAPIManaged}
                      apiAccountIds={apiAccountIds}
                    />
                  )}
                </React.Fragment>
              )
            })
          )}
        </tbody>
      </table>
    </div>
  )
}
