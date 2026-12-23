import { useState } from "react"
import { Holding, HoldingLot, MergedHolding } from "../../types"
import {
  cn,
  formatCurrencyByCode,
  formatPrice,
  formatShares,
  localDateInputToISOString,
  toDecimal,
  toLocalDateInputValue,
} from "../../utils"
import {
  ACTION_PILL,
  ACTION_PILL_DANGER,
  BADGE_BUY,
  BADGE_DIVIDEND,
  BADGE_SELL,
  BTN_PRIMARY,
  BTN_SECONDARY,
  INPUT_COMPACT_CLASS,
  LABEL_CLASS,
} from "../ui/styles"
import { computeCost, parseNonNegativeDecimal } from "./utils"

interface LotRowProps {
  holding: MergedHolding
  holdingId: string
  lot: HoldingLot
  isEditing: boolean
  onStartEdit: (lotId: string) => void
  onCancelEdit: () => void
  onSaveLot: (
    targetHoldingId: string,
    holding: Holding,
    lotId: string,
    updatedFields: Partial<HoldingLot>
  ) => Promise<boolean>
  onRequestDeleteLot: (holdingId: string, holding: Holding, lotId: string) => void
  showToast: (message: string, type: "success" | "error") => void
}

export default function LotRow({
  holding,
  holdingId,
  lot,
  isEditing,
  onStartEdit,
  onCancelEdit,
  onSaveLot,
  onRequestDeleteLot,
  showToast,
}: LotRowProps) {
  const [editingLotCost, setEditingLotCost] = useState("")
  const [editingLotValue, setEditingLotValue] = useState("")
  const [editingLotFee, setEditingLotFee] = useState("")
  const [editingLotShares, setEditingLotShares] = useState("")
  const [editingLotCostPrice, setEditingLotCostPrice] = useState("")
  const [editingLotDate, setEditingLotDate] = useState("")

  const isSell = lot.type === "sell"

  if (isEditing) {
    return (
      <div className="rounded-xl border border-[#DCE0E8] bg-[#FAFBFD] p-3.5">
        <div className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label className={LABEL_CLASS}>日期</label>
            <input
              type="date"
              value={editingLotDate}
              onChange={(e) => setEditingLotDate(e.target.value)}
              className={INPUT_COMPACT_CLASS}
            />
          </div>
          {holding.symbol && (
            <>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>单价</label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotCostPrice}
                  onChange={(e) => {
                    setEditingLotCostPrice(e.target.value)
                    const nextAmount = computeCost(e.target.value, editingLotShares)
                    if (isSell) setEditingLotValue(nextAmount)
                    else setEditingLotCost(nextAmount)
                  }}
                  className={cn(INPUT_COMPACT_CLASS, "w-24 font-mono")}
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>数量</label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotShares}
                  onChange={(e) => {
                    setEditingLotShares(e.target.value)
                    const nextAmount = computeCost(editingLotCostPrice, e.target.value)
                    if (isSell) setEditingLotValue(nextAmount)
                    else setEditingLotCost(nextAmount)
                  }}
                  className={cn(INPUT_COMPACT_CLASS, "w-20 font-mono")}
                />
              </div>
            </>
          )}
          {holding.symbol ? (
            <div className="flex flex-col gap-1">
              <label className={LABEL_CLASS}>{isSell ? "卖出金额" : "成本"}</label>
              <input
                type="number"
                placeholder="0"
                value={isSell ? editingLotValue : editingLotCost}
                readOnly
                className={cn(
                  INPUT_COMPACT_CLASS,
                  "w-24 cursor-not-allowed bg-[#EEF0F4] font-mono text-[#5A6272]"
                )}
              />
            </div>
          ) : (
            <>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>成本</label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotCost}
                  onChange={(e) => setEditingLotCost(e.target.value)}
                  className={cn(INPUT_COMPACT_CLASS, "w-24 font-mono")}
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>当前价值</label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotValue}
                  onChange={(e) => setEditingLotValue(e.target.value)}
                  className={cn(INPUT_COMPACT_CLASS, "w-24 font-mono")}
                />
              </div>
            </>
          )}
          <div className="flex flex-col gap-1">
            <label className={LABEL_CLASS}>手续费</label>
            <input
              type="number"
              placeholder="0"
              value={editingLotFee}
              onChange={(e) => setEditingLotFee(e.target.value)}
              className={cn(INPUT_COMPACT_CLASS, "w-20 font-mono")}
            />
          </div>
          <div className="flex shrink-0 gap-2">
            <button
              type="button"
              onClick={async () => {
                const feeStr = editingLotFee.trim() === "" ? "0" : editingLotFee.trim()
                const feeDec = parseNonNegativeDecimal(feeStr)
                if (!feeDec) {
                  showToast("请输入有效的非负手续费", "error")
                  return
                }
                if (holding.symbol) {
                  const priceDec = parseNonNegativeDecimal(editingLotCostPrice)
                  const sharesDec = parseNonNegativeDecimal(editingLotShares)
                  const amountDec = parseNonNegativeDecimal(
                    isSell ? editingLotValue : editingLotCost
                  )
                  if (!priceDec || !sharesDec || !sharesDec.isPositive() || !amountDec) {
                    showToast("请输入有效的单价、数量和金额", "error")
                    return
                  }
                  if (isSell && feeDec.isPositive() && !feeDec.lt(amountDec)) {
                    showToast("手续费必须小于卖出金额", "error")
                    return
                  }
                } else {
                  const sharesDec = parseNonNegativeDecimal(
                    editingLotShares.trim() === "" ? "0" : editingLotShares
                  )
                  const costDec = parseNonNegativeDecimal(editingLotCost)
                  const valueDec = parseNonNegativeDecimal(editingLotValue)
                  if (!sharesDec || !costDec || !valueDec) {
                    showToast("请输入有效的数量、成本和当前价值", "error")
                    return
                  }
                  if (isSell && feeDec.isPositive() && !feeDec.lt(valueDec)) {
                    showToast("手续费必须小于卖出金额", "error")
                    return
                  }
                }
                const saved = await onSaveLot(holdingId, holding, lot.id, {
                  date: editingLotDate ? localDateInputToISOString(editingLotDate) : lot.date,
                  costPrice: holding.symbol ? editingLotCostPrice : undefined,
                  shares: editingLotShares.trim() === "" ? "0" : editingLotShares.trim(),
                  cost: holding.symbol && isSell ? undefined : editingLotCost,
                  valueAdded: !holding.symbol || isSell ? editingLotValue : undefined,
                  fee: feeStr,
                })
                if (saved) {
                  setEditingLotDate("")
                }
              }}
              className={cn(BTN_PRIMARY, "h-8 rounded-lg px-3 text-xs")}
            >
              保存
            </button>
            <button
              type="button"
              onClick={() => {
                setEditingLotDate("")
                onCancelEdit()
              }}
              className={cn(BTN_SECONDARY, "h-8 rounded-lg px-3 text-xs")}
            >
              取消
            </button>
          </div>
        </div>
      </div>
    )
  }

  const isDividendReinvest = lot.source === "dividend_reinvest"
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#F1F3F6] py-2 text-xs font-mono last:border-0 last:pb-0">
      <span className="flex items-center gap-2">
        {isDividendReinvest ? (
          <span className={BADGE_DIVIDEND}>分红再投资</span>
        ) : lot.type === "sell" ? (
          <span className={BADGE_SELL}>卖出</span>
        ) : (
          <span className={BADGE_BUY}>买入</span>
        )}
        <span className="text-[#5A6272]">{new Date(lot.date).toLocaleDateString()}</span>
      </span>
      <div className="flex shrink-0 flex-wrap items-center gap-3 text-right sm:gap-4">
        {holding.symbol ? (
          <>
            <span className="w-28 text-right text-[#14161A]">
              <span className="font-sans text-[#9AA2B1]">单价 </span>
              {formatPrice(lot.costPrice || 0, holding.currency || "CNY")}
            </span>
            <span className="w-20 text-right text-[#4B5262]">
              <span className="text-[#9AA2B1]">× </span>
              {formatShares(lot.shares)}
            </span>
          </>
        ) : (
          <>
            <span className="w-20 text-right text-[#4B5262]">
              <span className="font-sans text-[#9AA2B1]">数量 </span>
              {formatShares(lot.shares)}份
            </span>
            <span className="w-28 text-right text-[#4B5262]">
              <span className="font-sans text-[#9AA2B1]">成本 </span>
              {formatCurrencyByCode(lot.cost || 0, holding.currency || "CNY")}
            </span>
            <span className="w-28 text-right text-[#14161A]">
              <span className="font-sans text-[#9AA2B1]">价值 </span>
              {formatCurrencyByCode(lot.valueAdded || 0, holding.currency || "CNY")}
            </span>
          </>
        )}
        {toDecimal(lot.fee).isPositive() && (
          <span className="text-[11px] text-[#767E8F]">
            <span className="font-sans text-[#9AA2B1]">手续费 </span>
            {formatCurrencyByCode(lot.fee || 0, holding.currency || "CNY")}
          </span>
        )}
        <div className="flex shrink-0 items-center gap-1 font-sans">
          {isDividendReinvest ? (
            <span className="whitespace-nowrap px-2 text-[11px] text-[#9AA2B1]">分红记录管理</span>
          ) : (
            <>
              <button
                type="button"
                onClick={() => {
                  setEditingLotDate(lot.date ? toLocalDateInputValue(lot.date) : "")
                  setEditingLotCost(String(lot.cost ?? 0))
                  setEditingLotValue(String(lot.valueAdded ?? lot.cost ?? 0))
                  setEditingLotFee(String(lot.fee || 0))
                  setEditingLotShares(String(lot.shares))
                  setEditingLotCostPrice(String(lot.costPrice || 0))
                  onStartEdit(lot.id)
                }}
                className={cn(ACTION_PILL, "whitespace-nowrap py-0.5 text-[11px]")}
              >
                编辑
              </button>
              <button
                type="button"
                onClick={() => onRequestDeleteLot(holdingId, holding, lot.id)}
                className={cn(ACTION_PILL_DANGER, "whitespace-nowrap py-0.5 text-[11px]")}
              >
                删除
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
