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
  BADGE_VALUATION,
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
  readOnly?: boolean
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
  readOnly = false,
}: LotRowProps) {
  const [editingLotCost, setEditingLotCost] = useState("")
  const [editingLotValue, setEditingLotValue] = useState("")
  const [editingLotFee, setEditingLotFee] = useState("")
  const [editingLotShares, setEditingLotShares] = useState("")
  const [editingLotCostPrice, setEditingLotCostPrice] = useState("")
  const [editingLotDate, setEditingLotDate] = useState("")

  const isSell = lot.type === "sell"
  const isValuation = lot.type === "valuation" || lot.source === "valuation"

  if (isEditing && !readOnly && !isValuation) {
    return (
      <div className="rounded-xl border border-[#DCE0E8] bg-[#FAFBFD] p-3.5">
        <div className="grid grid-cols-2 gap-2.5 sm:flex sm:flex-wrap sm:items-end sm:gap-3">
          <div className="col-span-2 flex flex-col gap-1 sm:col-span-1">
            <label className={LABEL_CLASS}>日期</label>
            <input
              type="date"
              value={editingLotDate}
              onChange={(e) => setEditingLotDate(e.target.value)}
              className={cn(INPUT_COMPACT_CLASS, "w-full sm:w-auto")}
            />
          </div>
          {holding.symbol && (
            <>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>单价</label>
                <input
                  type="number"
                  inputMode="decimal"
                  placeholder="0"
                  value={editingLotCostPrice}
                  onChange={(e) => {
                    setEditingLotCostPrice(e.target.value)
                    const nextAmount = computeCost(e.target.value, editingLotShares)
                    if (isSell) setEditingLotValue(nextAmount)
                    else setEditingLotCost(nextAmount)
                  }}
                  className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-24")}
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>数量</label>
                <input
                  type="number"
                  inputMode="decimal"
                  placeholder="0"
                  value={editingLotShares}
                  onChange={(e) => {
                    setEditingLotShares(e.target.value)
                    const nextAmount = computeCost(editingLotCostPrice, e.target.value)
                    if (isSell) setEditingLotValue(nextAmount)
                    else setEditingLotCost(nextAmount)
                  }}
                  className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-20")}
                />
              </div>
            </>
          )}
          {holding.symbol ? (
            <div className="flex flex-col gap-1">
              <label className={LABEL_CLASS}>{isSell ? "卖出金额" : "成本"}</label>
              <input
                type="number"
                inputMode="decimal"
                placeholder="0"
                value={isSell ? editingLotValue : editingLotCost}
                readOnly
                className={cn(
                  INPUT_COMPACT_CLASS,
                  "w-full cursor-not-allowed bg-[#EEF0F4] font-mono text-[#5A6272] sm:w-24"
                )}
              />
            </div>
          ) : (
            <>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>成本</label>
                <input
                  type="number"
                  inputMode="decimal"
                  placeholder="0"
                  value={editingLotCost}
                  onChange={(e) => setEditingLotCost(e.target.value)}
                  className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-24")}
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className={LABEL_CLASS}>当前价值</label>
                <input
                  type="number"
                  inputMode="decimal"
                  placeholder="0"
                  value={editingLotValue}
                  onChange={(e) => setEditingLotValue(e.target.value)}
                  className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-24")}
                />
              </div>
            </>
          )}
          <div className="flex flex-col gap-1">
            <label className={LABEL_CLASS}>手续费</label>
            <input
              type="number"
              inputMode="decimal"
              placeholder="0"
              value={editingLotFee}
              onChange={(e) => setEditingLotFee(e.target.value)}
              className={cn(INPUT_COMPACT_CLASS, "w-full font-mono sm:w-20")}
            />
          </div>
          <div className="col-span-2 flex shrink-0 justify-end gap-2 sm:w-auto">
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
                  if (!priceDec || !sharesDec || !sharesDec.gt(0) || !amountDec) {
                    showToast("请输入有效的单价、数量和金额", "error")
                    return
                  }
                  if (isSell && feeDec.gt(0) && !feeDec.lt(amountDec)) {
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
                  if (isSell && feeDec.gt(0) && !feeDec.lt(valueDec)) {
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
              className={cn(BTN_PRIMARY, "h-9 rounded-lg px-3 text-xs sm:h-8")}
            >
              保存
            </button>
            <button
              type="button"
              onClick={() => {
                setEditingLotDate("")
                onCancelEdit()
              }}
              className={cn(BTN_SECONDARY, "h-9 rounded-lg px-3 text-xs sm:h-8")}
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
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 border-b border-[#F1F3F6] py-2.5 text-xs font-mono last:border-0 last:pb-0 sm:py-2">
      <span className="flex shrink-0 items-center gap-2">
        {isDividendReinvest ? (
          <span className={BADGE_DIVIDEND}>分红再投资</span>
        ) : isValuation ? (
          <span className={BADGE_VALUATION}>估值调整</span>
        ) : lot.type === "sell" ? (
          <span className={BADGE_SELL}>卖出</span>
        ) : (
          <span className={BADGE_BUY}>买入</span>
        )}
        <span className="text-[#5A6272]">{new Date(lot.date).toLocaleDateString()}</span>
      </span>
      <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-right sm:gap-4">
        {holding.symbol ? (
          <>
            <span className="text-[#14161A] sm:w-28 sm:text-right">
              <span className="font-sans text-[#9AA2B1]">单价 </span>
              {formatPrice(lot.costPrice || 0, holding.currency || "CNY")}
            </span>
            <span className="text-[#4B5262] sm:w-20 sm:text-right">
              <span className="text-[#9AA2B1]">× </span>
              {formatShares(lot.shares)}
            </span>
          </>
        ) : isValuation ? (
          <span className="text-[#14161A] sm:w-32 sm:text-right">
            <span className="font-sans text-[#9AA2B1]">估值变动 </span>
            <span className="privacy-sensitive">
              {toDecimal(lot.valueAdded).gt(0) ? "+" : ""}
              {formatCurrencyByCode(lot.valueAdded || 0, holding.currency || "CNY")}
            </span>
          </span>
        ) : (
          <>
            <span className="text-[#4B5262] sm:w-20 sm:text-right">
              <span className="font-sans text-[#9AA2B1]">数量 </span>
              {formatShares(lot.shares)}份
            </span>
            <span className="text-[#4B5262] sm:w-28 sm:text-right">
              <span className="font-sans text-[#9AA2B1]">成本 </span>
              <span className="privacy-sensitive">
                {formatCurrencyByCode(lot.cost || 0, holding.currency || "CNY")}
              </span>
            </span>
            <span className="text-[#14161A] sm:w-28 sm:text-right">
              <span className="font-sans text-[#9AA2B1]">价值 </span>
              <span className="privacy-sensitive">
                {formatCurrencyByCode(lot.valueAdded || 0, holding.currency || "CNY")}
              </span>
            </span>
          </>
        )}
        {toDecimal(lot.fee).gt(0) && (
          <span className="text-[11px] text-[#767E8F]">
            <span className="font-sans text-[#9AA2B1]">手续费 </span>
            <span className="privacy-sensitive">
              {formatCurrencyByCode(lot.fee || 0, holding.currency || "CNY")}
            </span>
          </span>
        )}
        <div className="flex shrink-0 items-center gap-1 font-sans">
          {readOnly ? (
            <span className="whitespace-nowrap px-2 text-[11px] text-[#9AA2B1]">API 只读</span>
          ) : isDividendReinvest ? (
            <span className="whitespace-nowrap px-2 text-[11px] text-[#9AA2B1]">分红记录管理</span>
          ) : isValuation ? (
            <span className="whitespace-nowrap px-2 text-[11px] text-[#9AA2B1]">持仓估值管理</span>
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
                className={cn(ACTION_PILL, "whitespace-nowrap text-[11px] sm:py-0.5")}
              >
                编辑
              </button>
              <button
                type="button"
                onClick={() => onRequestDeleteLot(holdingId, holding, lot.id)}
                className={cn(ACTION_PILL_DANGER, "whitespace-nowrap text-[11px] sm:py-0.5")}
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
