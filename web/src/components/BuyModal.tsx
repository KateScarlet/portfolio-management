import { useState } from "react"
import Decimal from "decimal.js"
import { Account, Holding } from "../types"
import * as api from "../api"
import { localDateInputToISOString, toLocalDateInputValue } from "../utils"
import { useToast } from "./toast-context"

interface BuyModalProps {
  portfolioId: string
  holding: Holding
  onConfirm: (updatedHolding: Holding) => void
  onClose: () => void
  accounts?: Account[]
  accountId?: string
}

const NIL_UUID = "00000000-0000-0000-0000-000000000000"
const STANDARD_CURRENCIES = ["CNY", "USD", "HKD", "EUR", "GBP", "JPY"]

export default function BuyModal({
  portfolioId,
  holding,
  onConfirm,
  onClose,
  accounts = [],
  accountId: selectedAccountId,
}: BuyModalProps) {
  const isSymbolBased = !!holding.symbol
  const validHoldingAccountId =
    holding.accountId && holding.accountId !== NIL_UUID ? holding.accountId : ""

  const [buyShares, setBuyShares] = useState("")
  const [buyPrice, setBuyPrice] = useState(holding.price ? holding.price.toString() : "")
  const [costCurrency, setCostCurrency] = useState(holding.currency || "CNY")
  const [buyFee, setBuyFee] = useState("")
  const [buyDate, setBuyDate] = useState(() => toLocalDateInputValue())
  const [accountId, setAccountId] = useState(
    selectedAccountId ||
      validHoldingAccountId ||
      accounts.find((a) => a.isDefault)?.id ||
      accounts[0]?.id ||
      ""
  )

  const [manualPrice, setManualPrice] = useState("")
  const [manualShares, setManualShares] = useState("")
  const [manualValue, setManualValue] = useState("")

  const [submitting, setSubmitting] = useState(false)
  const { showToast } = useToast()

  const currencyOptions =
    holding.currency && !STANDARD_CURRENCIES.includes(holding.currency)
      ? [...STANDARD_CURRENCIES, holding.currency]
      : STANDARD_CURRENCIES

  const tryDecimal = (value: string): Decimal | null => {
    const trimmed = value.trim()
    if (!trimmed) return null
    try {
      const parsed = new Decimal(trimmed)
      return parsed.isFinite() ? parsed : null
    } catch {
      return null
    }
  }

  const handleConfirm = async () => {
    const feeNum = buyFee.trim() ? tryDecimal(buyFee) : new Decimal(0)
    if (!feeNum || feeNum.isNegative()) {
      showToast("请输入有效的手续费", "error")
      return
    }
    const dateMs = localDateInputToISOString(buyDate)

    if (isSymbolBased) {
      const sharesNum = tryDecimal(buyShares)
      const priceNum = tryDecimal(buyPrice)
      if (!sharesNum || sharesNum.isNegative() || sharesNum.isZero()) {
        showToast("请输入有效的买入份额", "error")
        return
      }
      if (!priceNum || priceNum.isNegative()) {
        showToast("请输入有效的买入单价", "error")
        return
      }

      setSubmitting(true)
      try {
        let finalCostPrice = priceNum
        let finalFee = feeNum
        const targetCurrency = holding.currency || "CNY"
        if (costCurrency !== targetCurrency) {
          let rate: Decimal | null = null
          try {
            const fxData = await api.fetchExchangeRate(`${costCurrency}${targetCurrency}`)
            rate = fxData?.rate ? tryDecimal(fxData.rate) : null
          } catch {
            rate = null
          }
          if (!rate || !rate.isPositive()) {
            showToast(`汇率获取失败 (${costCurrency}/${targetCurrency})，请稍后重试`, "error")
            return
          }
          finalCostPrice = priceNum.times(rate)
          finalFee = feeNum.times(rate)
        }

        const holdingPrice = tryDecimal(String(holding.price ?? "0")) ?? new Decimal(0)
        const result = await api.createHolding(portfolioId, {
          assetId: holding.assetId,
          symbol: holding.symbol,
          name: holding.name,
          market: holding.market,
          currency: targetCurrency,
          shares: sharesNum.toString(),
          price: holdingPrice.toString(),
          costPrice: finalCostPrice.toString(),
          value: sharesNum.times(holdingPrice).toString(),
          cost: sharesNum.times(finalCostPrice).toString(),
          fee: finalFee.toString(),
          date: dateMs,
          accountId,
        })
        onConfirm(result)
        onClose()
      } catch (e) {
        showToast(e instanceof Error ? e.message : "买入失败", "error")
      } finally {
        setSubmitting(false)
      }
    } else {
      const p = tryDecimal(manualPrice)
      const s = tryDecimal(manualShares)
      if (!p || !s || p.isNegative() || s.isNegative() || s.isZero()) {
        showToast("请输入有效的单价和份额", "error")
        return
      }
      const addedCost = p.times(s)

      const val = tryDecimal(manualValue)
      if (!val || val.isNegative() || val.isZero()) {
        showToast("请输入有效的当前价值", "error")
        return
      }

      setSubmitting(true)
      try {
        const result = await api.createHolding(portfolioId, {
          assetId: holding.assetId,
          symbol: "",
          name: holding.name,
          market: holding.market,
          currency: holding.currency || "CNY",
          shares: s.toString(),
          price: p.toString(),
          costPrice: p.toString(),
          value: val.toString(),
          cost: addedCost.toString(),
          fee: feeNum.toString(),
          date: dateMs,
          accountId,
        })
        onConfirm(result)
        onClose()
      } catch (e) {
        showToast(e instanceof Error ? e.message : "买入失败", "error")
      } finally {
        setSubmitting(false)
      }
    }
  }

  return (
    <div className="fixed inset-0 bg-[#1A1A1A]/80 z-50 flex items-center justify-center p-4 backdrop-blur-sm">
      <div className="bg-white rounded-2xl max-w-sm w-full p-6 shadow-2xl flex flex-col gap-6">
        <div>
          <h3 className="text-lg font-bold text-[#1A1A1A]">买入资产</h3>
          <p className="text-sm text-[#6C757D] mt-1">{holding.name || holding.symbol}</p>
        </div>

        <div className="space-y-4">
          {!selectedAccountId && accounts.length > 0 && (
            <div className="flex flex-col gap-2">
              <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                账户
              </label>
              <select
                value={accountId}
                onChange={(e) => setAccountId(e.target.value)}
                className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
              >
                {accounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                    {a.broker ? ` (${a.broker})` : ""}
                  </option>
                ))}
              </select>
            </div>
          )}

          {isSymbolBased ? (
            <>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  买入份额
                </label>
                <input
                  type="number"
                  value={buyShares}
                  onChange={(e) => setBuyShares(e.target.value)}
                  placeholder="0"
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  买入单价 {holding.price && holding.price !== "0" && `(当前: ${holding.price})`}
                </label>
                <div className="flex w-full">
                  <select
                    value={costCurrency}
                    onChange={(e) => setCostCurrency(e.target.value)}
                    className="px-2 py-2 border border-r-0 border-[#E9ECEF] rounded-l-lg text-xs bg-gray-50 focus:outline-none focus:border-[#1A1A1A] w-17.5"
                  >
                    {currencyOptions.map((cur) => (
                      <option key={cur} value={cur}>
                        {cur}
                      </option>
                    ))}
                  </select>
                  <input
                    type="number"
                    value={buyPrice}
                    onChange={(e) => setBuyPrice(e.target.value)}
                    placeholder="均价"
                    className="w-full px-3 py-2 border border-[#E9ECEF] rounded-r-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono min-w-0"
                  />
                </div>
              </div>
            </>
          ) : (
            <>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  单价
                </label>
                <input
                  type="number"
                  value={manualPrice}
                  onChange={(e) => setManualPrice(e.target.value)}
                  placeholder="买入单价"
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  份额
                </label>
                <input
                  type="number"
                  value={manualShares}
                  onChange={(e) => setManualShares(e.target.value)}
                  placeholder="数量"
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
              <div className="flex flex-col gap-2">
                <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
                  当前价值
                </label>
                <input
                  type="number"
                  value={manualValue}
                  onChange={(e) => setManualValue(e.target.value)}
                  placeholder="最新估值"
                  className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
                />
              </div>
            </>
          )}

          <div className="flex flex-col gap-2">
            <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
              日期
            </label>
            <input
              type="date"
              value={buyDate}
              onChange={(e) => setBuyDate(e.target.value)}
              className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A]"
            />
          </div>

          <div className="flex flex-col gap-2">
            <label className="text-[10px] uppercase tracking-widest text-[#ADB5BD] font-bold">
              手续费 (选填)
            </label>
            <input
              type="number"
              value={buyFee}
              onChange={(e) => setBuyFee(e.target.value)}
              placeholder="0"
              className="w-full px-3 py-2 border border-[#E9ECEF] rounded-lg text-sm bg-white focus:outline-none focus:border-[#1A1A1A] font-mono"
            />
          </div>
        </div>

        <div className="flex gap-3 justify-end pt-2 border-t border-[#F1F3F5]">
          <button
            onClick={onClose}
            className="px-4 py-2 text-sm font-medium text-[#6C757D] hover:bg-[#F8F9FA] rounded-xl transition-colors"
          >
            取消
          </button>
          <button
            onClick={handleConfirm}
            disabled={submitting}
            className="px-4 py-2 text-sm font-medium text-white bg-[#1A1A1A] hover:opacity-90 rounded-xl transition-opacity shadow-sm disabled:opacity-50"
          >
            {submitting ? "提交中..." : "确认买入"}
          </button>
        </div>
      </div>
    </div>
  )
}
