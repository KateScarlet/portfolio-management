import { useState } from "react"
import { Account, Holding, MergedHolding, MergedHoldingAccount } from "../types"
import {
  formatCurrencyByCode,
  localDateInputToISOString,
  toDecimal,
  toLocalDateInputValue,
} from "../utils"
import * as api from "../api"
import { useToast } from "./toast-context"

interface SellModalProps {
  portfolioId: string
  holding: Holding
  displayCurrency: string
  onConfirm: (soldHolding: Holding) => void
  onClose: () => void
  accounts?: Account[]
}

function parseDecimalInput(value: string) {
  try {
    const parsed = toDecimal(value)
    return parsed.isFinite() && !parsed.isNaN() ? parsed : null
  } catch {
    return null
  }
}

const NIL_UUID = "00000000-0000-0000-0000-000000000000"

export default function SellModal({
  portfolioId,
  holding,
  displayCurrency,
  onConfirm,
  onClose,
}: SellModalProps) {
  const mergedAccounts: MergedHoldingAccount[] =
    ("accounts" in holding ? (holding as MergedHolding).accounts : null) || []
  const initialAccountId =
    mergedAccounts.length > 0
      ? mergedAccounts[0].accountId
      : holding.accountId && holding.accountId !== NIL_UUID
        ? holding.accountId
        : ""
  const [accountId, setAccountId] = useState(initialAccountId)
  const initialAccount = mergedAccounts.find((a) => a.accountId === initialAccountId)
  const initialMaxShares = initialAccount ? initialAccount.shares : holding.shares || "0"
  const initialMaxValue = initialAccount ? initialAccount.value : holding.value || "0"
  const initialIsShareBased = Boolean(holding.symbol) && toDecimal(initialMaxShares).isPositive()
  const holdingCurrency = holding.currency || displayCurrency

  const [sellPrice, setSellPrice] = useState(
    initialIsShareBased ? (holding.price || "0").toString() : initialMaxValue.toString()
  )
  const [sellFee, setSellFee] = useState("")
  const [sellDate, setSellDate] = useState(() => toLocalDateInputValue())
  const [submitting, setSubmitting] = useState(false)

  const { showToast } = useToast()

  // 获取当前选中账户的持仓信息
  const selectedAccount = mergedAccounts.find((a) => a.accountId === accountId)
  const maxShares = selectedAccount ? selectedAccount.shares : holding.shares || "0"
  const maxValue = selectedAccount ? selectedAccount.value : holding.value || "0"
  const isShareBased = Boolean(holding.symbol) && toDecimal(maxShares).isPositive()
  const [sellShares, setSellShares] = useState(
    initialIsShareBased ? initialMaxShares.toString() : ""
  )

  // 当账户切换时，重置卖出份额/金额
  const handleAccountChange = (newAccountId: string) => {
    setAccountId(newAccountId)
    const newAccount = mergedAccounts.find((a) => a.accountId === newAccountId)
    const newMaxShares = newAccount ? newAccount.shares : holding.shares || "0"
    const newMaxValue = newAccount ? newAccount.value : holding.value || "0"
    if (Boolean(holding.symbol) && toDecimal(newMaxShares).isPositive()) {
      setSellShares(newMaxShares.toString())
      setSellPrice((holding.price || "0").toString())
    } else {
      setSellShares("")
      setSellPrice(newMaxValue.toString())
    }
  }

  const confirmSell = async () => {
    const parsedFee = sellFee.trim() ? parseDecimalInput(sellFee.trim()) : toDecimal(0)
    if (!parsedFee || parsedFee.isNegative()) {
      showToast("请输入有效的手续费", "error")
      return
    }
    const feeStr = parsedFee.toString()
    const dateMs = localDateInputToISOString(sellDate)

    if (isShareBased) {
      const sShares = parseDecimalInput(sellShares)
      const sPrice = parseDecimalInput(sellPrice)
      if (!sShares?.isPositive()) {
        showToast("请输入有效的卖出份额", "error")
        return
      }
      if (sShares.greaterThan(maxShares)) {
        showToast(`卖出份额不能超过持有量 ${maxShares}`, "error")
        return
      }
      if (!sPrice?.isPositive()) {
        showToast("请输入有效的卖出价格", "error")
        return
      }
      if (parsedFee.isPositive() && !parsedFee.lessThan(sShares.times(sPrice))) {
        showToast("手续费不能超过卖出收入", "error")
        return
      }

      const targetHoldingId =
        mergedAccounts.length > 0 ? selectedAccount?.holdingId || holding.id : holding.id

      setSubmitting(true)
      try {
        const result = await api.sellHolding(
          portfolioId,
          targetHoldingId,
          sellShares,
          sellPrice,
          feeStr,
          "0",
          dateMs
        )
        onConfirm(result.soldHolding)
        onClose()
      } catch (e) {
        console.error("Failed to sell holding", e)
        showToast(e instanceof Error ? e.message : "卖出失败，请重试", "error")
      } finally {
        setSubmitting(false)
      }
    } else {
      const sValue = parseDecimalInput(sellPrice)
      if (!sValue?.isPositive()) {
        showToast("请输入有效的卖出金额", "error")
        return
      }
      if (sValue.greaterThan(maxValue)) {
        showToast(
          `卖出金额不能超过持有值 ${formatCurrencyByCode(maxValue, holdingCurrency)}`,
          "error"
        )
        return
      }
      if (parsedFee.isPositive() && !parsedFee.lessThan(sValue)) {
        showToast("手续费不能超过卖出收入", "error")
        return
      }

      const targetHoldingId =
        mergedAccounts.length > 0 ? selectedAccount?.holdingId || holding.id : holding.id

      setSubmitting(true)
      try {
        const result = await api.sellHolding(
          portfolioId,
          targetHoldingId,
          "0",
          "0",
          feeStr,
          sellPrice,
          dateMs
        )
        onConfirm(result.soldHolding)
        onClose()
      } catch (e) {
        console.error("Failed to sell holding", e)
        showToast(e instanceof Error ? e.message : "卖出失败，请重试", "error")
      } finally {
        setSubmitting(false)
      }
    }
  }

  return (
    <div className="fixed inset-0 bg-[#1A1A1A]/80 z-50 flex items-center justify-center p-4 backdrop-blur-sm">
      <div className="bg-white rounded-2xl max-w-sm w-full p-6 shadow-2xl flex flex-col gap-6">
        <div>
          <h3 className="text-lg font-bold text-[#1A1A1A]">卖出资产</h3>
          <p className="text-sm text-[#6C757D] mt-1">{holding.name || holding.symbol}</p>
        </div>

        <div className="space-y-4">
          {mergedAccounts.length > 1 && (
            <div className="flex flex-col gap-2">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                账户
              </label>
              <select
                value={accountId}
                onChange={(e) => handleAccountChange(e.target.value)}
                className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
              >
                {mergedAccounts.map((a) => (
                  <option key={a.accountId} value={a.accountId}>
                    {Boolean(holding.symbol) && toDecimal(a.shares).isPositive()
                      ? `${a.accountName} (${a.shares}股)`
                      : `${a.accountName} (${formatCurrencyByCode(a.value, holdingCurrency)})`}
                  </option>
                ))}
              </select>
            </div>
          )}

          {isShareBased ? (
            <>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  卖出份额 (最多: {maxShares})
                </label>
                <input
                  type="number"
                  value={sellShares}
                  onChange={(e) => setSellShares(e.target.value)}
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
                />
              </div>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  卖出单价 (参考: {holding.price || 0})
                </label>
                <input
                  type="number"
                  value={sellPrice}
                  onChange={(e) => setSellPrice(e.target.value)}
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
                />
              </div>
            </>
          ) : (
            <div className="flex flex-col gap-2">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                卖出金额 (最多: {formatCurrencyByCode(maxValue, holdingCurrency)})
              </label>
              <input
                type="number"
                value={sellPrice}
                onChange={(e) => setSellPrice(e.target.value)}
                className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
                placeholder="输入要卖出的总价值"
              />
            </div>
          )}
        </div>

        <div className="flex flex-col gap-2">
          <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
            日期
          </label>
          <input
            type="date"
            value={sellDate}
            onChange={(e) => setSellDate(e.target.value)}
            className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
          />
        </div>

        <div className="flex flex-col gap-2">
          <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
            手续费 (选填)
          </label>
          <input
            type="number"
            value={sellFee}
            onChange={(e) => setSellFee(e.target.value)}
            className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
            placeholder="0"
          />
        </div>

        <div className="flex gap-3 justify-end pt-2 border-t border-[#F1F3F5]">
          <button
            onClick={onClose}
            className="px-4 py-2 text-sm font-medium text-[#6C757D] hover:bg-[#F8F9FA] rounded-xl transition-colors"
          >
            取消
          </button>
          <button
            onClick={confirmSell}
            disabled={submitting}
            className="px-4 py-2 text-sm font-medium text-white bg-orange-500 hover:bg-orange-600 rounded-xl transition-colors shadow-sm disabled:opacity-50"
          >
            {submitting ? "提交中..." : "确认卖出"}
          </button>
        </div>
      </div>
    </div>
  )
}
