import { Dividend, Holding, HoldingLot, MergedHolding } from "../../types"
import { formatCurrencyByCode, formatShares, toDecimal } from "../../utils"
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
}

export default function HoldingExpandedDetail({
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
}: HoldingExpandedDetailProps) {
  return (
    <tr className="bg-[#F8F9FA]">
      <td colSpan={7} className="px-6 pb-4">
        <div className="space-y-3">
          {groups.map((group, gi) => {
            const groupKey = `${holding.id}-${group.holdingId}`
            const isCollapsed = collapsedAccounts.has(groupKey)
            return (
              <div key={gi} className={`${gi > 0 ? "mt-4" : ""}`}>
                {group.name && group.lots.length > 0 && (
                  <div
                    className="flex items-center justify-between px-3 py-2 rounded cursor-pointer select-none hover:bg-[#E9ECEF] transition-colors mb-2"
                    onClick={() => onToggleAccount(groupKey)}
                  >
                    <div className="flex items-center gap-2">
                      <span
                        className="text-[10px] text-[#ADB5BD] transition-transform"
                        style={{
                          transform: isCollapsed ? "rotate(-90deg)" : "rotate(0)",
                        }}
                      >
                        ▼
                      </span>
                      <span className="text-xs font-semibold text-[#1A1A1A]">{group.name}</span>
                    </div>
                    <span className="text-[10px] text-[#6C757D]">{group.lots.length} 个记录</span>
                  </div>
                )}
                {!isCollapsed && (
                  <div className="space-y-1">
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
                      />
                    ))}
                  </div>
                )}
              </div>
            )
          })}
          {dividends.length > 0 && (
            <div className="mt-3 pt-3 border-t border-[#DEE2E6]">
              <div className="text-xs font-medium text-[#6C757D] mb-2">分红记录</div>
              {dividends.map((div) => {
                const divAccountName =
                  holding.accounts && holding.accounts.length > 1
                    ? holding.accounts.find((a) => a.holdingId === div.holdingId)?.accountName
                    : undefined
                return (
                  <div
                    key={div.id}
                    className="flex justify-between items-center text-xs font-mono pb-2"
                  >
                    <span className="flex items-center gap-2">
                      <span className="text-[9px] bg-yellow-100 text-yellow-600 px-1.5 py-0.5 rounded font-bold">
                        {div.type === "reinvest" ? "再投资" : "现金"}
                      </span>
                      {divAccountName && (
                        <span className="text-[10px] bg-gray-100 text-[#6C757D] px-1.5 py-0.5 rounded">
                          {divAccountName}
                        </span>
                      )}
                      {new Date(div.paymentDate).toLocaleDateString()}
                    </span>
                    <div className="flex items-center gap-2 text-right">
                      <span className="w-24 text-right text-yellow-600">
                        +{formatCurrencyByCode(div.netAmount, div.currency || "CNY")}
                      </span>
                      {div.type === "reinvest" && toDecimal(div.reinvestedShares).isPositive() && (
                        <span className="w-20 text-right text-[#6C757D]">
                          ×{formatShares(div.reinvestedShares)}
                        </span>
                      )}
                      <button
                        onClick={() => onEditDividend(div)}
                        className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors"
                      >
                        编辑
                      </button>
                      <button
                        onClick={() => onDeleteDividend(div)}
                        className="text-[10px] text-[#ADB5BD] hover:text-red-500 transition-colors"
                      >
                        删除
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </div>
      </td>
    </tr>
  )
}
