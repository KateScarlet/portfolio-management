import { useState } from "react"
import { Holding, HoldingLot, MergedHolding } from "../../types"
import {
  formatCurrencyByCode,
  formatPrice,
  formatShares,
  localDateInputToISOString,
  toDecimal,
  toLocalDateInputValue,
} from "../../utils"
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
      <div className="bg-[#F8F9FA] -mx-2 px-4 py-3 rounded-lg border-b border-[#E9ECEF]">
        <div className="flex flex-wrap items-end gap-3">
          <div className="flex flex-col gap-1">
            <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
              日期
            </label>
            <input
              type="date"
              value={editingLotDate}
              onChange={(e) => setEditingLotDate(e.target.value)}
              className="px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
            />
          </div>
          {holding.symbol && (
            <>
              <div className="flex flex-col gap-1">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  单价
                </label>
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
                  className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  数量
                </label>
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
                  className="w-20 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
            </>
          )}
          {holding.symbol ? (
            <div className="flex flex-col gap-1">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                {isSell ? "卖出金额" : "成本"}
              </label>
              <input
                type="number"
                placeholder="0"
                value={isSell ? editingLotValue : editingLotCost}
                readOnly
                className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm font-mono bg-gray-100 text-[#6C757D] cursor-not-allowed"
              />
            </div>
          ) : (
            <>
              <div className="flex flex-col gap-1">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  成本
                </label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotCost}
                  onChange={(e) => setEditingLotCost(e.target.value)}
                  className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
                />
              </div>
              <div className="flex flex-col gap-1">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  当前价值
                </label>
                <input
                  type="number"
                  placeholder="0"
                  value={editingLotValue}
                  onChange={(e) => setEditingLotValue(e.target.value)}
                  className="w-24 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
                />
              </div>
            </>
          )}
          <div className="flex flex-col gap-1">
            <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
              手续费
            </label>
            <input
              type="number"
              placeholder="0"
              value={editingLotFee}
              onChange={(e) => setEditingLotFee(e.target.value)}
              className="w-20 px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white font-mono focus:outline-none focus:border-[#1A1A1A]"
            />
          </div>
          <div className="flex gap-2 shrink-0 pb-0.5">
            <button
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
              className="text-xs bg-[#1A1A1A] text-white px-4 py-2 rounded-full hover:opacity-90 transition-opacity"
            >
              保存
            </button>
            <button
              onClick={() => {
                setEditingLotDate("")
                onCancelEdit()
              }}
              className="text-xs bg-[#F8F9FA] border border-[#DEE2E6] text-[#1A1A1A] px-4 py-2 rounded-full hover:bg-gray-50 font-medium transition-colors"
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
    <div className="flex justify-between items-center text-xs font-mono border-b border-[#F1F3F5] last:border-0 pb-2 last:pb-0">
      <span className="flex items-center gap-2">
        {isDividendReinvest ? (
          <span className="text-[9px] bg-yellow-50 text-yellow-700 px-1.5 py-0.5 rounded">
            分红再投资
          </span>
        ) : lot.type === "sell" ? (
          <span className="text-[9px] bg-orange-50 text-orange-500 px-1.5 py-0.5 rounded">
            卖出
          </span>
        ) : (
          <span className="text-[9px] bg-blue-50 text-blue-500 px-1.5 py-0.5 rounded">买入</span>
        )}
        <span className="text-[#6C757D]">{new Date(lot.date).toLocaleDateString()}</span>
      </span>
      <div className="flex items-center gap-4 text-right shrink-0">
        {holding.symbol ? (
          <>
            <span className="w-28 text-right">
              <span className="text-[#ADB5BD]">单价 </span>
              {formatPrice(lot.costPrice || 0, holding.currency || "CNY")}
            </span>
            <span className="w-20 text-right">
              <span className="text-[#ADB5BD]">× </span>
              {formatShares(lot.shares)}
            </span>
          </>
        ) : (
          <>
            <span className="w-20 text-right">
              <span className="text-[#ADB5BD]">数量 </span>
              {formatShares(lot.shares)}份
            </span>
            <span className="w-28 text-right">
              <span className="text-[#ADB5BD]">成本 </span>
              {formatCurrencyByCode(lot.cost || 0, holding.currency || "CNY")}
            </span>
            <span className="w-28 text-right">
              <span className="text-[#ADB5BD]">价值 </span>
              {formatCurrencyByCode(lot.valueAdded || 0, holding.currency || "CNY")}
            </span>
          </>
        )}
        {toDecimal(lot.fee).isPositive() && (
          <span className="w-20 text-[10px] text-[#ADB5BD] text-right">
            手续费 {formatCurrencyByCode(lot.fee || 0, holding.currency || "CNY")}
          </span>
        )}
        <div className="flex gap-2 shrink-0">
          {isDividendReinvest ? (
            <span className="text-[10px] text-[#ADB5BD] whitespace-nowrap">分红记录管理</span>
          ) : (
            <>
              <button
                onClick={() => {
                  setEditingLotDate(lot.date ? toLocalDateInputValue(lot.date) : "")
                  setEditingLotCost(String(lot.cost ?? 0))
                  setEditingLotValue(String(lot.valueAdded ?? lot.cost ?? 0))
                  setEditingLotFee(String(lot.fee || 0))
                  setEditingLotShares(String(lot.shares))
                  setEditingLotCostPrice(String(lot.costPrice || 0))
                  onStartEdit(lot.id)
                }}
                className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors whitespace-nowrap"
              >
                编辑
              </button>
              <button
                onClick={() => onRequestDeleteLot(holdingId, holding, lot.id)}
                className="text-[10px] text-[#ADB5BD] hover:text-[#495057] transition-colors whitespace-nowrap"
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
