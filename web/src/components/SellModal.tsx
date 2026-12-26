import { useId, useState } from "react"
import { TrendingDown } from "lucide-react"
import { Account, Holding, MergedHolding, MergedHoldingAccount } from "../types"
import {
  cn,
  formatCurrencyByCode,
  localDateInputToISOString,
  toDecimal,
  toLocalDateInputValue,
} from "../utils"
import * as api from "../api"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_DANGER, BTN_GHOST, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface SellModalProps {
  portfolioId: string
  holding: Holding
  displayCurrency: string
  onConfirm: (soldHolding: Holding) => void
  onClose: () => void
  accounts?: Account[]
}

type TradeMode = "shares" | "amount"

function parseDecimalInput(value: string) {
  const trimmed = value.trim()
  if (!trimmed) return null
  try {
    const parsed = toDecimal(trimmed)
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
  accounts = [],
}: SellModalProps) {
  const apiAccountIds = new Set(accounts.filter((a) => a.managementType === "api").map((a) => a.id))
  const allMergedAccounts: MergedHoldingAccount[] =
    ("accounts" in holding ? (holding as MergedHolding).accounts : null) || []
  const mergedAccounts =
    apiAccountIds.size > 0
      ? allMergedAccounts.filter((a) => !apiAccountIds.has(a.accountId))
      : allMergedAccounts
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
  const isSymbolBased = Boolean(holding.symbol)
  const initialHasShares = toDecimal(initialMaxShares).gt(0)
  const holdingCurrency = holding.currency || displayCurrency

  const computeManualUnitPrice = (valueStr: string, sharesStr: string) => {
    const s = toDecimal(sharesStr)
    const v = toDecimal(valueStr)
    if (s.gt(0) && v.gt(0)) {
      return v.div(s).toDecimalPlaces(6).toString()
    }
    return ""
  }

  const computeSymbolMaxAmount = (sharesStr: string, priceStr: string, fallbackValue: string) => {
    const s = toDecimal(sharesStr)
    const p = parseDecimalInput(priceStr)
    if (s.gt(0) && p && p.gt(0)) {
      return s.times(p).toString()
    }
    return fallbackValue
  }

  const [sellMode, setSellMode] = useState<TradeMode>(
    isSymbolBased && initialHasShares ? "shares" : "amount"
  )
  const [sellShares, setSellShares] = useState(initialHasShares ? initialMaxShares.toString() : "")
  const [sellPrice, setSellPrice] = useState(
    isSymbolBased
      ? (holding.price || "0").toString()
      : computeManualUnitPrice(initialMaxValue.toString(), initialMaxShares.toString())
  )
  const [sellAmount, setSellAmount] = useState(
    isSymbolBased
      ? computeSymbolMaxAmount(
          initialMaxShares.toString(),
          (holding.price || "0").toString(),
          initialMaxValue.toString()
        )
      : initialMaxValue.toString()
  )
  const [sellFee, setSellFee] = useState("")
  const [sellDate, setSellDate] = useState(() => toLocalDateInputValue())
  const titleId = useId()
  const [submitting, setSubmitting] = useState(false)

  const { showToast } = useToast()

  // 获取当前选中账户的持仓信息
  const selectedAccount = mergedAccounts.find((a) => a.accountId === accountId)
  const maxShares = selectedAccount ? selectedAccount.shares : holding.shares || "0"
  const maxValue = selectedAccount ? selectedAccount.value : holding.value || "0"
  const hasShares = toDecimal(maxShares).gt(0)

  const parsedSellShares = parseDecimalInput(sellShares)
  const parsedSellPrice = parseDecimalInput(sellPrice)
  const parsedSellAmount = parseDecimalInput(sellAmount)

  const maxSymbolAmount =
    isSymbolBased && hasShares && parsedSellPrice && parsedSellPrice.gt(0)
      ? toDecimal(maxShares).times(parsedSellPrice)
      : toDecimal(maxValue)

  const manualRefPrice =
    !isSymbolBased && hasShares && toDecimal(maxValue).gt(0)
      ? toDecimal(maxValue).div(maxShares).toDecimalPlaces(4).toString()
      : "0"

  const estimatedProceeds =
    sellMode === "shares" &&
    parsedSellShares &&
    parsedSellShares.gt(0) &&
    parsedSellPrice &&
    parsedSellPrice.gt(0)
      ? parsedSellShares.times(parsedSellPrice)
      : null

  const estimatedSellShares =
    sellMode === "amount" &&
    isSymbolBased &&
    parsedSellAmount &&
    parsedSellAmount.gt(0) &&
    parsedSellPrice &&
    parsedSellPrice.gt(0)
      ? parsedSellAmount.div(parsedSellPrice)
      : null

  const estimatedManualShares =
    sellMode === "amount" &&
    !isSymbolBased &&
    hasShares &&
    toDecimal(maxValue).gt(0) &&
    parsedSellAmount &&
    parsedSellAmount.gt(0)
      ? toDecimal(maxShares).times(parsedSellAmount).div(maxValue)
      : null

  // 当账户切换时，重置卖出份额/金额
  const handleAccountChange = (newAccountId: string) => {
    setAccountId(newAccountId)
    const newAccount = mergedAccounts.find((a) => a.accountId === newAccountId)
    const newMaxShares = newAccount ? newAccount.shares : holding.shares || "0"
    const newMaxValue = newAccount ? newAccount.value : holding.value || "0"
    const newHasShares = toDecimal(newMaxShares).gt(0)

    if (!newHasShares && sellMode === "shares") {
      setSellMode("amount")
    }
    setSellShares(newHasShares ? newMaxShares.toString() : "")
    if (isSymbolBased) {
      const nextPrice = (holding.price || "0").toString()
      setSellPrice(nextPrice)
      setSellAmount(
        computeSymbolMaxAmount(newMaxShares.toString(), nextPrice, newMaxValue.toString())
      )
    } else {
      setSellPrice(computeManualUnitPrice(newMaxValue.toString(), newMaxShares.toString()))
      setSellAmount(newMaxValue.toString())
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
    const targetHoldingId =
      mergedAccounts.length > 0 ? selectedAccount?.holdingId || holding.id : holding.id

    if (sellMode === "shares") {
      const sShares = parseDecimalInput(sellShares)
      const sPrice = parseDecimalInput(sellPrice)
      if (!sShares?.gt(0)) {
        showToast("请输入有效的卖出份额", "error")
        return
      }
      if (sShares.greaterThan(maxShares)) {
        showToast(`卖出份额不能超过持有量 ${maxShares}`, "error")
        return
      }
      if (!sPrice?.gt(0)) {
        showToast("请输入有效的卖出价格", "error")
        return
      }
      const grossProceeds = sShares.times(sPrice)
      if (!isSymbolBased && grossProceeds.greaterThan(maxValue)) {
        showToast(
          `卖出金额不能超过持有值 ${formatCurrencyByCode(maxValue, holdingCurrency)}，请先更新持仓估值`,
          "error"
        )
        return
      }
      if (parsedFee.gt(0) && !parsedFee.lessThan(grossProceeds)) {
        showToast("手续费不能超过卖出收入", "error")
        return
      }

      setSubmitting(true)
      try {
        const result = await api.sellHolding(
          portfolioId,
          targetHoldingId,
          sellShares.trim(),
          sellPrice.trim(),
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
    } else if (isSymbolBased) {
      const sAmount = parseDecimalInput(sellAmount)
      const sPrice = parseDecimalInput(sellPrice)
      if (!sAmount?.gt(0)) {
        showToast("请输入有效的卖出金额", "error")
        return
      }
      if (!sPrice?.gt(0)) {
        showToast("请输入有效的卖出价格", "error")
        return
      }
      const currentMaxAmount = toDecimal(maxShares).times(sPrice)
      if (sAmount.greaterThan(currentMaxAmount)) {
        showToast(
          `卖出金额不能超过持有值 ${formatCurrencyByCode(currentMaxAmount.toString(), holdingCurrency)}`,
          "error"
        )
        return
      }
      if (parsedFee.gt(0) && !parsedFee.lessThan(sAmount)) {
        showToast("手续费不能超过卖出收入", "error")
        return
      }

      setSubmitting(true)
      try {
        const result = await api.sellHolding(
          portfolioId,
          targetHoldingId,
          "0",
          sellPrice.trim(),
          feeStr,
          sellAmount.trim(),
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
      const sValue = parseDecimalInput(sellAmount)
      if (!sValue?.gt(0)) {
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
      if (parsedFee.gt(0) && !parsedFee.lessThan(sValue)) {
        showToast("手续费不能超过卖出收入", "error")
        return
      }

      setSubmitting(true)
      try {
        const result = await api.sellHolding(
          portfolioId,
          targetHoldingId,
          "0",
          "0",
          feeStr,
          sellAmount.trim(),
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
    <Modal
      onClose={onClose}
      closeDisabled={submitting}
      titleId={titleId}
      maxWidthClass="max-w-md"
      backdropAlign="responsive"
    >
      <ModalHeader
        title="卖出资产"
        subtitle={holding.name || holding.symbol}
        titleId={titleId}
        icon={<TrendingDown className="h-5 w-5" />}
        iconClassName="bg-red-50 text-red-600"
        onClose={onClose}
        closeDisabled={submitting}
      />

      <div className="scrollbar-thin flex-1 space-y-4 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
        <div className="grid grid-cols-2 gap-1 rounded-xl bg-[#EFF1F5] p-1">
          <button
            type="button"
            disabled={submitting || !hasShares}
            title={!hasShares ? "当前持仓份额为 0，仅支持按金额卖出" : undefined}
            onClick={() => setSellMode("shares")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              sellMode === "shares"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]",
              !hasShares && "cursor-not-allowed opacity-50 hover:text-[#5A6272]"
            )}
          >
            按份额
          </button>
          <button
            type="button"
            disabled={submitting}
            onClick={() => setSellMode("amount")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              sellMode === "amount"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            按金额
          </button>
        </div>

        {mergedAccounts.length > 1 && (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>账户</label>
            <select
              value={accountId}
              onChange={(e) => handleAccountChange(e.target.value)}
              className={INPUT_CLASS}
            >
              {mergedAccounts.map((a) => (
                <option key={a.accountId} value={a.accountId}>
                  {Boolean(holding.symbol) && toDecimal(a.shares).gt(0)
                    ? `${a.accountName} (${a.shares}股)`
                    : `${a.accountName} (${formatCurrencyByCode(a.value, holdingCurrency)})`}
                </option>
              ))}
            </select>
          </div>
        )}

        {sellMode === "shares" ? (
          <>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>卖出份额 (最多: {maxShares})</label>
              <input
                type="number"
                inputMode="decimal"
                value={sellShares}
                onChange={(e) => setSellShares(e.target.value)}
                className={cn(INPUT_CLASS, "font-mono")}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>
                卖出单价 (参考: {isSymbolBased ? holding.price || 0 : manualRefPrice})
              </label>
              <input
                type="number"
                inputMode="decimal"
                value={sellPrice}
                onChange={(e) => setSellPrice(e.target.value)}
                className={cn(INPUT_CLASS, "font-mono")}
              />
              {estimatedProceeds && (
                <p className="text-xs text-[#6B7280]">
                  预计卖出金额:{" "}
                  <span className="font-mono font-medium text-[#14161A]">
                    {formatCurrencyByCode(estimatedProceeds.toString(), holdingCurrency)}
                  </span>
                </p>
              )}
            </div>
          </>
        ) : isSymbolBased ? (
          <>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>
                卖出金额 (最多: {formatCurrencyByCode(maxSymbolAmount.toString(), holdingCurrency)})
              </label>
              <input
                type="number"
                inputMode="decimal"
                value={sellAmount}
                onChange={(e) => setSellAmount(e.target.value)}
                className={cn(INPUT_CLASS, "font-mono")}
                placeholder="输入要卖出的总金额"
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>卖出单价 (参考: {holding.price || 0})</label>
              <input
                type="number"
                inputMode="decimal"
                value={sellPrice}
                onChange={(e) => setSellPrice(e.target.value)}
                className={cn(INPUT_CLASS, "font-mono")}
              />
              {estimatedSellShares && (
                <p className="text-xs text-[#6B7280]">
                  预计卖出份额:{" "}
                  <span className="font-mono font-medium text-[#14161A]">
                    {estimatedSellShares.toDecimalPlaces(8).toString()}
                  </span>
                </p>
              )}
            </div>
          </>
        ) : (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>
              卖出金额 (最多: {formatCurrencyByCode(maxValue, holdingCurrency)})
            </label>
            <input
              type="number"
              inputMode="decimal"
              value={sellAmount}
              onChange={(e) => setSellAmount(e.target.value)}
              className={cn(INPUT_CLASS, "font-mono")}
              placeholder="输入要卖出的总价值"
            />
            {estimatedManualShares && (
              <p className="text-xs text-[#6B7280]">
                预计扣减份额:{" "}
                <span className="font-mono font-medium text-[#14161A]">
                  {estimatedManualShares.toDecimalPlaces(8).toString()}
                </span>
              </p>
            )}
          </div>
        )}

        <div className="flex flex-col gap-1.5">
          <label className={LABEL_CLASS}>日期</label>
          <input
            type="date"
            value={sellDate}
            onChange={(e) => setSellDate(e.target.value)}
            className={INPUT_CLASS}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className={LABEL_CLASS}>手续费 (选填)</label>
          <input
            type="number"
            inputMode="decimal"
            value={sellFee}
            onChange={(e) => setSellFee(e.target.value)}
            className={cn(INPUT_CLASS, "font-mono")}
            placeholder="0"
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
          onClick={confirmSell}
          disabled={submitting}
          className={cn(BTN_DANGER, "flex-[1.5] sm:flex-none")}
        >
          {submitting ? "提交中..." : "确认卖出"}
        </button>
      </ModalFooter>
    </Modal>
  )
}
