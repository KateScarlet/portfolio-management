import { useId, useState } from "react"
import Decimal from "decimal.js"
import { TrendingUp } from "lucide-react"
import { Account, Holding, MergedHolding, MergedHoldingAccount } from "../types"
import * as api from "../api"
import {
  cn,
  formatCurrencyByCode,
  localDateInputToISOString,
  toLocalDateInputValue,
} from "../utils"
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

type TradeMode = "shares" | "amount"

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
  const holdingCurrency = holding.currency || "CNY"
  const initialHoldingPrice = holding.price ? holding.price.toString() : ""
  const validHoldingAccountId =
    holding.accountId && holding.accountId !== NIL_UUID ? holding.accountId : ""
  const mergedAccounts: MergedHoldingAccount[] =
    ("accounts" in holding ? (holding as MergedHolding).accounts : null) || []

  const getManualAccountSnapshot = (targetAccountId: string) => {
    if (mergedAccounts.length > 0) {
      const matched = mergedAccounts.find((a) => a.accountId === targetAccountId)
      return matched
        ? { shares: String(matched.shares || "0"), value: String(matched.value || "0") }
        : { shares: "0", value: "0" }
    }
    if (!targetAccountId || !validHoldingAccountId || targetAccountId === validHoldingAccountId) {
      return { shares: String(holding.shares || "0"), value: String(holding.value || "0") }
    }
    return { shares: "0", value: "0" }
  }

  const parsePositiveDecimal = (raw: string): Decimal | null => {
    try {
      const d = new Decimal(raw)
      return d.isFinite() && d.gt(0) ? d : null
    } catch {
      return null
    }
  }

  const computeManualRefPrice = (sharesStr: string, valueStr: string) => {
    const s = parsePositiveDecimal(sharesStr)
    const v = parsePositiveDecimal(valueStr)
    if (s && v) {
      return v.div(s).toDecimalPlaces(6).toString()
    }
    return ""
  }

  const manualAccounts = accounts.filter((a) => a.managementType !== "api")
  const initialAccountId =
    selectedAccountId ||
    (manualAccounts.some((a) => a.id === validHoldingAccountId) ? validHoldingAccountId : "") ||
    manualAccounts.find((a) => a.isDefault)?.id ||
    manualAccounts[0]?.id ||
    ""
  const [accountId, setAccountId] = useState(initialAccountId)

  const currentManualSnapshot = getManualAccountSnapshot(accountId)
  const existingManualShares = parsePositiveDecimal(currentManualSnapshot.shares)
  const manualHasExistingShares = !isSymbolBased && existingManualShares !== null
  const currentManualRefPrice = manualHasExistingShares
    ? computeManualRefPrice(currentManualSnapshot.shares, currentManualSnapshot.value)
    : ""

  const [buyMode, setBuyMode] = useState<TradeMode>("shares")
  const [buyShares, setBuyShares] = useState("")
  const [buyAmount, setBuyAmount] = useState("")
  const [buyPrice, setBuyPrice] = useState(initialHoldingPrice)
  const [buyPriceTouched, setBuyPriceTouched] = useState(false)
  const [costCurrency, setCostCurrency] = useState(holdingCurrency)
  const [buyFee, setBuyFee] = useState("")
  const [buyDate, setBuyDate] = useState(() => toLocalDateInputValue())

  const [manualPrice, setManualPrice] = useState("")
  const [manualShares, setManualShares] = useState("")
  const [manualAmount, setManualAmount] = useState("")
  const [manualAmountPrice, setManualAmountPrice] = useState(() => {
    if (isSymbolBased) return ""
    const initSnap = getManualAccountSnapshot(initialAccountId)
    return computeManualRefPrice(initSnap.shares, initSnap.value)
  })
  const [manualValue, setManualValue] = useState("")

  const handleAccountChange = (nextAccountId: string) => {
    setAccountId(nextAccountId)
    if (!isSymbolBased) {
      const nextSnap = getManualAccountSnapshot(nextAccountId)
      setManualAmountPrice(computeManualRefPrice(nextSnap.shares, nextSnap.value))
    }
  }

  const handleCostCurrencyChange = (nextCurrency: string) => {
    setCostCurrency(nextCurrency)
    if (!buyPriceTouched) {
      setBuyPrice(nextCurrency === holdingCurrency ? initialHoldingPrice : "")
    }
  }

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

  const parsedBuyShares = tryDecimal(buyShares)
  const parsedBuyAmount = tryDecimal(buyAmount)
  const parsedBuyPrice = tryDecimal(buyPrice)
  const parsedManualPrice = tryDecimal(manualPrice)
  const parsedManualShares = tryDecimal(manualShares)
  const parsedManualAmount = tryDecimal(manualAmount)
  const parsedManualAmountPrice = tryDecimal(manualAmountPrice)

  const estimatedSymbolAmount =
    isSymbolBased &&
    buyMode === "shares" &&
    parsedBuyShares &&
    parsedBuyShares.gt(0) &&
    parsedBuyPrice &&
    !parsedBuyPrice.isNegative()
      ? parsedBuyShares.times(parsedBuyPrice)
      : null

  const estimatedSymbolShares =
    isSymbolBased &&
    buyMode === "amount" &&
    parsedBuyAmount &&
    parsedBuyAmount.gt(0) &&
    parsedBuyPrice &&
    parsedBuyPrice.gt(0)
      ? parsedBuyAmount.div(parsedBuyPrice)
      : null

  const estimatedManualCost =
    !isSymbolBased &&
    buyMode === "shares" &&
    parsedManualPrice &&
    !parsedManualPrice.isNegative() &&
    parsedManualShares &&
    parsedManualShares.gt(0)
      ? parsedManualPrice.times(parsedManualShares)
      : null

  const estimatedManualAmountShares =
    manualHasExistingShares &&
    buyMode === "amount" &&
    parsedManualAmount &&
    parsedManualAmount.gt(0) &&
    parsedManualAmountPrice &&
    parsedManualAmountPrice.gt(0)
      ? parsedManualAmount.div(parsedManualAmountPrice)
      : null

  const handleConfirm = async () => {
    const feeNum = buyFee.trim() ? tryDecimal(buyFee) : new Decimal(0)
    if (!feeNum || feeNum.isNegative()) {
      showToast("请输入有效的手续费", "error")
      return
    }
    const dateMs = localDateInputToISOString(buyDate)

    if (isSymbolBased) {
      let sharesNum: Decimal
      let priceNum: Decimal
      let amountNum: Decimal

      if (buyMode === "shares") {
        const parsedS = tryDecimal(buyShares)
        const parsedP = tryDecimal(buyPrice)
        if (!parsedS || parsedS.isNegative() || parsedS.isZero()) {
          showToast("请输入有效的买入份额", "error")
          return
        }
        if (!parsedP || parsedP.isNegative()) {
          showToast("请输入有效的买入单价", "error")
          return
        }
        sharesNum = parsedS
        priceNum = parsedP
        amountNum = parsedS.times(parsedP)
      } else {
        const parsedA = tryDecimal(buyAmount)
        const parsedP = tryDecimal(buyPrice)
        if (!parsedA || parsedA.isNegative() || parsedA.isZero()) {
          showToast("请输入有效的买入金额", "error")
          return
        }
        if (!parsedP || !parsedP.gt(0)) {
          showToast("按金额买入时请输入大于 0 的买入单价", "error")
          return
        }
        amountNum = parsedA
        priceNum = parsedP
        sharesNum = parsedA.div(parsedP)
      }

      setSubmitting(true)
      try {
        let finalCostPrice = priceNum
        let finalCost = amountNum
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
          if (!rate || !rate.gt(0)) {
            showToast(`汇率获取失败 (${costCurrency}/${targetCurrency})，请稍后重试`, "error")
            return
          }
          finalCostPrice = priceNum.times(rate)
          finalCost = amountNum.times(rate)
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
          cost: finalCost.toString(),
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
    } else if (buyMode === "shares") {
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
    } else {
      const amountNum = tryDecimal(manualAmount)
      if (!amountNum || amountNum.isNegative() || amountNum.isZero()) {
        showToast("请输入有效的买入金额", "error")
        return
      }

      let computedShares = "0"
      let computedPrice = "0"
      if (manualHasExistingShares) {
        const unitPrice = tryDecimal(manualAmountPrice)
        if (!unitPrice || !unitPrice.gt(0)) {
          showToast("当前持仓已有份额，按金额买入时请输入大于 0 的买入单价", "error")
          return
        }
        computedShares = amountNum.div(unitPrice).toString()
        computedPrice = unitPrice.toString()
      }

      const val = manualValue.trim() ? tryDecimal(manualValue) : amountNum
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
          currency: holdingCurrency,
          shares: computedShares,
          price: computedPrice,
          costPrice: computedPrice,
          value: val.toString(),
          cost: amountNum.toString(),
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
        <div className="grid grid-cols-2 gap-1 rounded-xl bg-[#EFF1F5] p-1">
          <button
            type="button"
            disabled={submitting}
            onClick={() => setBuyMode("shares")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              buyMode === "shares"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            按份额
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={() => setBuyMode("amount")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              buyMode === "amount"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            按金额
          </button>
        </div>

        {!selectedAccountId && accounts.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>账户</label>
            <select
              value={accountId}
              onChange={(e) => handleAccountChange(e.target.value)}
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
          buyMode === "shares" ? (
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
                  买入单价{" "}
                  {holding.price &&
                    holding.price !== "0" &&
                    `(当前: ${holding.price} ${holdingCurrency})`}
                </label>
                <div className="flex w-full">
                  <select
                    value={costCurrency}
                    onChange={(e) => handleCostCurrencyChange(e.target.value)}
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
                    onChange={(e) => {
                      setBuyPriceTouched(true)
                      setBuyPrice(e.target.value)
                    }}
                    placeholder="均价"
                    className={cn(INPUT_CLASS, "min-w-0 rounded-l-none font-mono")}
                  />
                </div>
                {estimatedSymbolAmount && (
                  <p className="text-xs text-[#6B7280]">
                    预计买入金额:{" "}
                    <span className="font-mono font-medium text-[#14161A]">
                      {formatCurrencyByCode(estimatedSymbolAmount.toString(), costCurrency)}
                    </span>
                  </p>
                )}
              </div>
            </>
          ) : (
            <>
              <div className="flex flex-col gap-1.5">
                <label className={LABEL_CLASS}>买入金额</label>
                <div className="flex w-full">
                  <select
                    value={costCurrency}
                    onChange={(e) => handleCostCurrencyChange(e.target.value)}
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
                    value={buyAmount}
                    onChange={(e) => setBuyAmount(e.target.value)}
                    placeholder="买入总金额"
                    className={cn(INPUT_CLASS, "min-w-0 rounded-l-none font-mono")}
                  />
                </div>
              </div>
              <div className="flex flex-col gap-1.5">
                <label className={LABEL_CLASS}>
                  买入单价 ({costCurrency})
                  {holding.price &&
                    holding.price !== "0" &&
                    ` (当前: ${holding.price} ${holdingCurrency})`}
                </label>
                <input
                  type="number"
                  inputMode="decimal"
                  value={buyPrice}
                  onChange={(e) => {
                    setBuyPriceTouched(true)
                    setBuyPrice(e.target.value)
                  }}
                  placeholder="均价"
                  className={cn(INPUT_CLASS, "font-mono")}
                />
                {estimatedSymbolShares && (
                  <p className="text-xs text-[#6B7280]">
                    预计买入份额:{" "}
                    <span className="font-mono font-medium text-[#14161A]">
                      {estimatedSymbolShares.toDecimalPlaces(8).toString()}
                    </span>
                  </p>
                )}
              </div>
            </>
          )
        ) : buyMode === "shares" ? (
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
              {estimatedManualCost && (
                <p className="text-xs text-[#6B7280]">
                  预计买入成本:{" "}
                  <span className="font-mono font-medium text-[#14161A]">
                    {formatCurrencyByCode(
                      estimatedManualCost.toString(),
                      holding.currency || "CNY"
                    )}
                  </span>
                </p>
              )}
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
        ) : (
          <>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>买入金额</label>
              <input
                type="number"
                inputMode="decimal"
                value={manualAmount}
                onChange={(e) => setManualAmount(e.target.value)}
                placeholder="买入总金额"
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
            {manualHasExistingShares && (
              <div className="flex flex-col gap-1.5">
                <label className={LABEL_CLASS}>
                  买入单价{currentManualRefPrice ? ` (参考: ${currentManualRefPrice})` : ""}
                </label>
                <input
                  type="number"
                  inputMode="decimal"
                  value={manualAmountPrice}
                  onChange={(e) => setManualAmountPrice(e.target.value)}
                  placeholder="用于换算新增份额"
                  className={cn(INPUT_CLASS, "font-mono")}
                />
                {estimatedManualAmountShares && (
                  <p className="text-xs text-[#6B7280]">
                    预计新增份额:{" "}
                    <span className="font-mono font-medium text-[#14161A]">
                      {estimatedManualAmountShares.toDecimalPlaces(8).toString()}
                    </span>
                  </p>
                )}
              </div>
            )}
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>当前价值 (选填)</label>
              <input
                type="number"
                inputMode="decimal"
                value={manualValue}
                onChange={(e) => setManualValue(e.target.value)}
                placeholder="留空则与买入金额一致"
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
          <label className={LABEL_CLASS}>
            手续费 ({isSymbolBased && costCurrency !== holdingCurrency ? `${costCurrency}, ` : ""}
            选填)
          </label>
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
