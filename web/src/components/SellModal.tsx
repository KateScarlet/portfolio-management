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
  const titleId = useId()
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
              <label className={LABEL_CLASS}>卖出单价 (参考: {holding.price || 0})</label>
              <input
                type="number"
                inputMode="decimal"
                value={sellPrice}
                onChange={(e) => setSellPrice(e.target.value)}
                className={cn(INPUT_CLASS, "font-mono")}
              />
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
              value={sellPrice}
              onChange={(e) => setSellPrice(e.target.value)}
              className={cn(INPUT_CLASS, "font-mono")}
              placeholder="输入要卖出的总价值"
            />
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
