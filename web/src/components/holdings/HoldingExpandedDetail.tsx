import { ChevronDown, ChevronRight } from "lucide-react"
import { Dividend, Holding, HoldingLot, MergedHolding } from "../../types"
import { cn, formatCurrencyByCode, formatShares, toDecimal } from "../../utils"
import { ACTION_PILL, ACTION_PILL_DANGER, BADGE_DIVIDEND, BADGE_NEUTRAL } from "../ui/styles"
import LotRow from "./LotRow"
import { LotGroup } from "./utils"

interface HoldingExpandedDetailProps {
  holding: MergedHolding
  groups: LotGroup[]
  collapsedAccounts: Set<string>
  onToggleAccount: (groupKey: string) => void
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
  dividends: Dividend[]
  onEditDividend: (dividend: Dividend) => void
  onDeleteDividend: (dividend: Dividend) => void
  showToast: (message: string, type: "success" | "error") => void
  readOnly?: boolean
  apiAccountIds?: Set<string>
}

export function HoldingExpandedDetailContent({
  holding,
  groups,
  collapsedAccounts,
  onToggleAccount,
  editingLotId,
  onStartEditLot,
  onCancelEditLot,
  onSaveLot,
  onRequestDeleteLot,
  dividends,
  onEditDividend,
  onDeleteDividend,
  showToast,
  readOnly = false,
  apiAccountIds,
}: HoldingExpandedDetailProps) {
  const isSubHoldingReadOnly = (targetHoldingId: string) => {
    if (readOnly) return true
    if (!apiAccountIds || apiAccountIds.size === 0) return false
    if (holding.accounts && holding.accounts.length > 0) {
      const matched = holding.accounts.find((a) => a.holdingId === targetHoldingId)
      if (matched) return apiAccountIds.has(matched.accountId)
    }
    return apiAccountIds.has(holding.accountId)
  }

  return (
    <div className="space-y-4 rounded-xl border border-[#E6E9EF] bg-white p-3 sm:p-4">
      {groups.map((group, gi) => {
        const groupKey = `${holding.id}-${group.holdingId}`
        const isCollapsed = collapsedAccounts.has(groupKey)
        const groupReadOnly = isSubHoldingReadOnly(group.holdingId)
        return (
          <div key={gi} className={gi > 0 ? "border-t border-[#EEF0F4] pt-4" : ""}>
            {group.name && group.lots.length > 0 && (
              <button
                type="button"
                className="mb-2 flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-left transition-colors hover:bg-[#F4F5F7]"
                onClick={() => onToggleAccount(groupKey)}
              >
                <span className="flex items-center gap-1.5">
                  {isCollapsed ? (
                    <ChevronRight className="h-3.5 w-3.5 text-[#9AA2B1]" />
                  ) : (
                    <ChevronDown className="h-3.5 w-3.5 text-[#9AA2B1]" />
                  )}
                  <span className="text-xs font-semibold text-[#14161A]">{group.name}</span>
                  {groupReadOnly && (
                    <span className="rounded-full bg-indigo-50 px-2 py-0.5 text-[10px] font-medium text-indigo-700">
                      API 只读
                    </span>
                  )}
                </span>
                <span className={BADGE_NEUTRAL}>{group.lots.length} 笔记录</span>
              </button>
            )}
            {!isCollapsed && (
              <div className="space-y-1 px-1">
                {group.lots.map((lot) => (
                  <LotRow
                    key={lot.id}
                    holding={holding}
                    holdingId={group.holdingId}
                    lot={lot}
                    isEditing={editingLotId === lot.id}
                    onStartEdit={onStartEditLot}
                    onCancelEdit={onCancelEditLot}
                    onSaveLot={onSaveLot}
                    onRequestDeleteLot={onRequestDeleteLot}
                    showToast={showToast}
                    readOnly={groupReadOnly}
                  />
                ))}
              </div>
            )}
          </div>
        )
      })}
      {dividends.length > 0 && (
        <div className="border-t border-[#EEF0F4] pt-3">
          <div className="mb-2 px-1 text-xs font-semibold text-[#5A6272]">分红记录</div>
          <div className="divide-y divide-[#F1F3F6] px-1">
            {dividends.map((div) => {
              const divAccountName =
                holding.accounts && holding.accounts.length > 1
                  ? holding.accounts.find((a) => a.holdingId === div.holdingId)?.accountName
                  : undefined
              const divReadOnly = isSubHoldingReadOnly(div.holdingId)
              return (
                <div
                  key={div.id}
                  className="flex flex-wrap items-center justify-between gap-2 py-2.5 text-xs font-mono last:pb-0 sm:py-2"
                >
                  <span className="flex items-center gap-2">
                    <span className={BADGE_DIVIDEND}>
                      {div.type === "reinvest" ? "再投资" : "现金"}
                    </span>
                    {divAccountName && <span className={BADGE_NEUTRAL}>{divAccountName}</span>}
                    <span className="text-[#5A6272]">
                      {new Date(div.paymentDate).toLocaleDateString()}
                    </span>
                  </span>
                  <div className="flex flex-wrap items-center justify-end gap-x-2 gap-y-1 text-right">
                    <span className="privacy-sensitive font-medium text-amber-700 sm:w-24 sm:text-right">
                      +{formatCurrencyByCode(div.netAmount, div.currency || "CNY")}
                    </span>
                    {div.type === "reinvest" && toDecimal(div.reinvestedShares).isPositive() && (
                      <span className="text-[#767E8F] sm:w-20 sm:text-right">
                        ×{formatShares(div.reinvestedShares)}
                      </span>
                    )}
                    <div className="flex items-center gap-1 font-sans">
                      {divReadOnly ? (
                        <span className="whitespace-nowrap px-2 text-[11px] text-[#9AA2B1]">
                          API 只读
                        </span>
                      ) : (
                        <>
                          <button
                            type="button"
                            onClick={() => onEditDividend(div)}
                            className={cn(ACTION_PILL, "text-[11px] sm:py-0.5")}
                          >
                            编辑
                          </button>
                          <button
                            type="button"
                            onClick={() => onDeleteDividend(div)}
                            className={cn(ACTION_PILL_DANGER, "text-[11px] sm:py-0.5")}
                          >
                            删除
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

export default function HoldingExpandedDetail(props: HoldingExpandedDetailProps) {
  return (
    <tr className="bg-[#FAFBFD]">
      <td colSpan={7} className="px-6 py-4">
        <HoldingExpandedDetailContent {...props} />
      </td>
    </tr>
  )
}
