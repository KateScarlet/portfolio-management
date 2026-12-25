import type Decimal from "decimal.js"
import { ChevronDown, ChevronRight } from "lucide-react"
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
import { BADGE_CURRENCY, BADGE_NEUTRAL, BTN_SECONDARY } from "../ui/styles"
import HoldingActions from "./HoldingActions"
import { HoldingExpandedDetailContent } from "./HoldingExpandedDetail"
import HoldingValuationEditor from "./HoldingValuationEditor"
import { computeHoldingDisplay } from "./display"
import type { LotGroup } from "./utils"

interface HoldingsMobileListProps {
  totalHoldingsCount: number
  filteredHoldings: MergedHolding[]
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

export default function HoldingsMobileList({
  totalHoldingsCount,
  filteredHoldings,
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
}: HoldingsMobileListProps) {
  return (
    <div className="divide-y divide-[#EEF0F4] bg-white">
      {totalHoldingsCount === 0 ? (
        <div className="px-4 py-12 text-center text-sm text-[#9AA2B1]">
          暂无资产明细，请在上方点击“录入资产”开始构建组合。
        </div>
      ) : filteredHoldings.length === 0 ? (
        <div className="px-4 py-12 text-center text-sm text-[#9AA2B1]">
          <p>没有符合筛选条件的持仓</p>
          <button
            type="button"
            onClick={onResetFilter}
            className={cn(BTN_SECONDARY, "mt-3 h-8 px-3 text-xs")}
          >
            重置筛选
          </button>
        </div>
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
            <div key={h.id} className="px-4 py-3.5">
              <div
                className="flex cursor-pointer items-start justify-between gap-3"
                onClick={() => onToggleExpand(h.id)}
              >
                <div className="flex min-w-0 items-start gap-2.5">
                  {isExpanded ? (
                    <ChevronDown className="mt-2.5 h-4 w-4 shrink-0 text-[#767E8F]" />
                  ) : (
                    <ChevronRight className="mt-2.5 h-4 w-4 shrink-0 text-[#BFC6D2]" />
                  )}
                  <AssetIcon assetId={h.assetId} />
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="truncate font-mono text-sm font-medium text-[#14161A]">
                        {h.symbol || h.name || "手工资产"}
                      </span>
                      {h.lots && h.lots.length > 0 && (
                        <span className={cn(BADGE_NEUTRAL, "font-sans text-[10px]")}>
                          {h.lots.length} 笔
                        </span>
                      )}
                      <span className={BADGE_CURRENCY}>{metrics.currency}</span>
                    </div>
                    <p className="mt-0.5 truncate text-[11px] text-[#767E8F]">
                      {h.symbol ? `${h.name} · ${def.name}` : def.name}
                    </p>
                    {h.tags && h.tags.length > 0 && (
                      <div className="mt-1 flex flex-wrap gap-1">
                        {h.tags.map((tg) => (
                          <TagBadge
                            key={tg.id}
                            tag={tg}
                            onClick={onSelectTag ? () => onSelectTag(tg.id) : undefined}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                </div>

                <div className="shrink-0 text-right font-mono">
                  <p className="privacy-sensitive text-sm font-semibold text-[#14161A]">
                    {formatCurrencyByCode(h.value, metrics.currency)}
                  </p>
                  {metrics.weightPct !== null && (
                    <p className="text-[10px] text-[#9AA2B1]">
                      占比 {metrics.weightPct.toFixed(1)}%
                    </p>
                  )}
                  {metrics.hasFiniteNumbers ? (
                    <>
                      <p
                        className={cn(
                          "privacy-sensitive mt-0.5 text-xs font-medium",
                          metrics.profitColor
                        )}
                      >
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
                    </>
                  ) : (
                    <p className="mt-0.5 text-xs text-[#9AA2B1]">-</p>
                  )}
                </div>
              </div>

              {editingValueId === h.id && (
                <div className="mt-2.5 rounded-xl border border-[#DCE0E8] bg-[#FAFBFD] p-2.5">
                  <p className="mb-1.5 text-[11px] font-medium text-[#5A6272]">更新当前估值</p>
                  <HoldingValuationEditor
                    holding={h}
                    editingHoldingId={editingValueHoldingId}
                    value={tempEditValue}
                    fullWidth
                    onHoldingIdChange={onEditingHoldingIdChange}
                    onValueChange={onTempEditValueChange}
                    onSave={() => onSaveEditValue(h)}
                    onCancel={onCancelEditValue}
                  />
                </div>
              )}

              <div className="mt-2.5 grid grid-cols-2 gap-2 rounded-xl bg-[#FAFBFD] px-3 py-2 text-xs">
                <div className="min-w-0">
                  <p className="text-[11px] text-[#767E8F]">净值 & 份额</p>
                  {h.symbol ? (
                    <p className="mt-0.5 truncate font-mono text-[#4B5262]">
                      {formatPrice(h.price, metrics.currency)}{" "}
                      <span className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</span>
                    </p>
                  ) : toDecimal(h.shares).isPositive() ? (
                    <p className="mt-0.5 truncate font-mono text-[#4B5262]">
                      {formatPrice(toDecimal(h.value).div(h.shares).toString(), metrics.currency)}{" "}
                      <span className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</span>
                    </p>
                  ) : (
                    <p className="mt-0.5 text-[#9AA2B1]">-</p>
                  )}
                </div>
                <div className="min-w-0 text-right">
                  <p className="text-[11px] text-[#767E8F]">净投入</p>
                  {metrics.hasCost || metrics.hasDividends ? (
                    <div className="mt-0.5 font-mono text-[#4B5262]">
                      <p className="privacy-sensitive truncate">
                        {metrics.hasCost ? formatCurrencyByCode(h.cost, metrics.currency) : "-"}
                      </p>
                      {metrics.hasDividends && (
                        <p className="truncate text-[11px] text-amber-700">
                          累计分红{" "}
                          <span className="privacy-sensitive">
                            {formatCurrencyByCode(h.totalDividends || "0", metrics.currency)}
                          </span>
                        </p>
                      )}
                    </div>
                  ) : (
                    <p className="mt-0.5 text-[#9AA2B1]">-</p>
                  )}
                </div>
              </div>

              <div
                className="mt-2.5 flex flex-wrap items-center gap-1 border-t border-[#F1F3F6] pt-2.5"
                onClick={(e) => e.stopPropagation()}
              >
                <HoldingActions
                  holding={h}
                  variant="card"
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
              </div>

              {isExpanded && (
                <div className="mt-3">
                  <HoldingExpandedDetailContent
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
                </div>
              )}
            </div>
          )
        })
      )}
    </div>
  )
}
