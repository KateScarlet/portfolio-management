import { useId, useState } from "react"
import Decimal from "decimal.js"
import { TrendingUp } from "lucide-react"
import { Account, Holding } from "../types"
import * as api from "../api"
import { cn, localDateInputToISOString, toLocalDateInputValue } from "../utils"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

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
  const manualAccounts = accounts.filter((a) => a.managementType !== "api")
  const [accountId, setAccountId] = useState(
    selectedAccountId ||
      (manualAccounts.some((a) => a.id === validHoldingAccountId) ? validHoldingAccountId : "") ||
      manualAccounts.find((a) => a.isDefault)?.id ||
      manualAccounts[0]?.id ||
      ""
  )

  const [manualPrice, setManualPrice] = useState("")
  const [manualShares, setManualShares] = useState("")
  const [manualValue, setManualValue] = useState("")

  const titleId = useId()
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
    <Modal
      onClose={onClose}
      closeDisabled={submitting}
      titleId={titleId}
      maxWidthClass="max-w-md"
      backdropAlign="responsive"
    >
      <ModalHeader
        title="买入资产"
        subtitle={holding.name || holding.symbol}
        titleId={titleId}
        icon={<TrendingUp className="h-5 w-5" />}
        iconClassName="bg-emerald-50 text-emerald-700"
        onClose={onClose}
        closeDisabled={submitting}
      />

      <div className="scrollbar-thin flex-1 space-y-4 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
        {!selectedAccountId && accounts.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>账户</label>
            <select
              value={accountId}
              onChange={(e) => setAccountId(e.target.value)}
              className={INPUT_CLASS}
            >
              {accounts
                .filter((a) => a.managementType !== "api")
                .map((a) => (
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
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>买入份额</label>
              <input
                type="number"
                inputMode="decimal"
                value={buyShares}
                onChange={(e) => setBuyShares(e.target.value)}
                placeholder="0"
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>
                买入单价 {holding.price && holding.price !== "0" && `(当前: ${holding.price})`}
              </label>
              <div className="flex w-full">
                <select
                  value={costCurrency}
                  onChange={(e) => setCostCurrency(e.target.value)}
                  className="h-10 w-20 shrink-0 rounded-l-xl border border-r-0 border-[#DCE0E8] bg-[#FAFBFD] px-2.5 text-base font-medium text-[#374151] outline-none transition-all hover:border-[#BFC6D2] focus:z-10 focus:border-[#14161A] focus:ring-3 focus:ring-[#14161A]/8 sm:text-xs"
                >
                  {currencyOptions.map((cur) => (
                    <option key={cur} value={cur}>
                      {cur}
                    </option>
                  ))}
                </select>
                <input
                  type="number"
                  inputMode="decimal"
                  value={buyPrice}
                  onChange={(e) => setBuyPrice(e.target.value)}
                  placeholder="均价"
                  className={cn(INPUT_CLASS, "min-w-0 rounded-l-none font-mono")}
                />
              </div>
            </div>
          </>
        ) : (
          <>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>单价</label>
              <input
                type="number"
                inputMode="decimal"
                value={manualPrice}
                onChange={(e) => setManualPrice(e.target.value)}
                placeholder="买入单价"
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>份额</label>
              <input
                type="number"
                inputMode="decimal"
                value={manualShares}
                onChange={(e) => setManualShares(e.target.value)}
                placeholder="数量"
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>当前价值</label>
              <input
                type="number"
                inputMode="decimal"
                value={manualValue}
                onChange={(e) => setManualValue(e.target.value)}
                placeholder="最新估值"
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
          </>
        )}

        <div className="flex flex-col gap-1.5">
          <label className={LABEL_CLASS}>日期</label>
          <input
            type="date"
            value={buyDate}
            onChange={(e) => setBuyDate(e.target.value)}
            className={INPUT_CLASS}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className={LABEL_CLASS}>手续费 (选填)</label>
          <input
            type="number"
            inputMode="decimal"
            value={buyFee}
            onChange={(e) => setBuyFee(e.target.value)}
            placeholder="0"
            className={cn(INPUT_CLASS, "font-mono")}
          />
        </div>
      </div>

      <ModalFooter className="gap-2.5 sm:gap-2.5">
        <button
          type="button"
          onClick={onClose}
          disabled={submitting}
          className={cn(BTN_GHOST, "flex-1 sm:flex-none")}
        >
          取消
        </button>
        <button
          type="button"
          onClick={handleConfirm}
          disabled={submitting}
          className={cn(BTN_PRIMARY, "flex-[1.5] sm:flex-none")}
        >
          {submitting ? "提交中..." : "确认买入"}
        </button>
      </ModalFooter>
    </Modal>
  )
}
