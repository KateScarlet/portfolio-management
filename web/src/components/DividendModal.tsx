import { useId, useMemo, useState } from "react"
import Decimal from "decimal.js"
import { Coins } from "lucide-react"
import { Account, Dividend, Holding, MergedHolding, MergedHoldingAccount } from "../types"
import * as api from "../api"
import { cn, localDateInputToISOString, toLocalDateInputValue } from "../utils"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface DividendModalProps {
  portfolioId: string
  holding: Holding
  dividend?: Dividend
  onConfirm: (savedDividend: Dividend) => void | Promise<void>
  onClose: () => void
  accounts?: Account[]
}

function parseDecimal(value: string): Decimal | null {
  try {
    const parsed = new Decimal(value)
    return parsed.isFinite() ? parsed : null
  } catch {
    return null
  }
}

export default function DividendModal({
  portfolioId,
  holding,
  dividend,
  onConfirm,
  onClose,
  accounts = [],
}: DividendModalProps) {
  const apiAccountIds = new Set(accounts.filter((a) => a.managementType === "api").map((a) => a.id))
  const allMergedAccounts: MergedHoldingAccount[] =
    ("accounts" in holding ? (holding as MergedHolding).accounts : null) || []
  const mergedAccounts =
    apiAccountIds.size > 0
      ? allMergedAccounts.filter((a) => !apiAccountIds.has(a.accountId))
      : allMergedAccounts
  const [selectedHoldingId, setSelectedHoldingId] = useState(
    dividend?.holdingId || (mergedAccounts.length > 0 ? mergedAccounts[0].holdingId : holding.id)
  )
  const [grossAmount, setGrossAmount] = useState(dividend?.grossAmount ?? "")
  const [taxAmount, setTaxAmount] = useState(dividend?.taxAmount ?? "0")
  const [type, setType] = useState<"cash" | "reinvest">(dividend?.type ?? "cash")
  const [paymentDate, setPaymentDate] = useState(() => toLocalDateInputValue(dividend?.paymentDate))
  const [reinvestmentPrice, setReinvestmentPrice] = useState(
    dividend?.reinvestmentPrice && new Decimal(dividend.reinvestmentPrice).gt(0)
      ? dividend.reinvestmentPrice
      : holding.price || ""
  )
  const [note, setNote] = useState(dividend?.note ?? "")
  const titleId = useId()
  const [submitting, setSubmitting] = useState(false)
  const { showToast } = useToast()

  const netAmount = useMemo(() => {
    const gross = parseDecimal(grossAmount)
    const tax = parseDecimal(taxAmount || "0")
    return gross && tax ? gross.minus(tax) : null
  }, [grossAmount, taxAmount])

  const submit = async () => {
    const gross = parseDecimal(grossAmount)
    const tax = parseDecimal(taxAmount || "0")
    const price = parseDecimal(reinvestmentPrice)
    if (!gross?.gt(0)) {
      showToast("请输入大于 0 的分红总额", "error")
      return
    }
    if (!tax || tax.isNegative() || tax.greaterThanOrEqualTo(gross)) {
      showToast("预扣税必须大于等于 0 且小于分红总额", "error")
      return
    }
    if (!paymentDate) {
      showToast("请选择支付日期", "error")
      return
    }
    if (type === "reinvest" && !price?.gt(0)) {
      showToast("请输入大于 0 的再投资价格", "error")
      return
    }

    const payload = {
      grossAmount: gross.toString(),
      taxAmount: tax.toString(),
      type,
      paymentDate: localDateInputToISOString(paymentDate),
      reinvestmentPrice: type === "reinvest" ? price!.toString() : "0",
      note: note.trim() || undefined,
    }

    setSubmitting(true)
    try {
      let savedDividend: Dividend
      if (dividend) {
        savedDividend = await api.updateDividend(portfolioId, dividend.id, payload)
      } else {
        savedDividend = await api.recordDividend(portfolioId, {
          holdingId: selectedHoldingId,
          ...payload,
        })
      }
      await onConfirm(savedDividend)
      onClose()
      showToast(dividend ? "分红记录已更新" : "分红记录成功", "success")
    } catch (error) {
      showToast(error instanceof Error ? error.message : "保存分红失败", "error")
    } finally {
      setSubmitting(false)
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
        title={dividend ? "编辑分红" : "记录分红"}
        subtitle={`${holding.name || holding.symbol} · ${holding.currency || "CNY"}`}
        titleId={titleId}
        icon={<Coins className="h-5 w-5" />}
        iconClassName="bg-amber-50 text-amber-700"
        onClose={onClose}
        closeDisabled={submitting}
      />

      <div className="scrollbar-thin flex-1 space-y-4 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
        {!dividend && mergedAccounts.length > 1 && (
          <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
            账户
            <select
              value={selectedHoldingId}
              onChange={(event) => setSelectedHoldingId(event.target.value)}
              className={cn(INPUT_CLASS, "font-normal")}
            >
              {mergedAccounts.map((acc) => (
                <option key={acc.holdingId} value={acc.holdingId}>
                  {acc.accountName || "未分配"} ({acc.shares}股)
                </option>
              ))}
            </select>
          </label>
        )}
        <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
          分红总额
          <input
            type="number"
            inputMode="decimal"
            min="0"
            step="any"
            value={grossAmount}
            onChange={(event) => setGrossAmount(event.target.value)}
            className={cn(INPUT_CLASS, "font-mono font-normal")}
          />
        </label>
        <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
          预扣税
          <input
            type="number"
            inputMode="decimal"
            min="0"
            step="any"
            value={taxAmount}
            onChange={(event) => setTaxAmount(event.target.value)}
            className={cn(INPUT_CLASS, "font-mono font-normal")}
          />
        </label>
        <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
          支付日期
          <input
            type="date"
            value={paymentDate}
            onChange={(event) => setPaymentDate(event.target.value)}
            className={cn(INPUT_CLASS, "font-normal")}
          />
        </label>
        <div className="grid grid-cols-2 gap-1 rounded-xl bg-[#EFF1F5] p-1">
          <button
            type="button"
            onClick={() => setType("cash")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              type === "cash"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            现金分红
          </button>
          <button
            type="button"
            onClick={() => setType("reinvest")}
            className={cn(
              "h-9 rounded-lg text-sm font-medium transition-all",
              type === "reinvest"
                ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            红利再投资
          </button>
        </div>
        {type === "reinvest" && (
          <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
            再投资价格
            <input
              type="number"
              inputMode="decimal"
              min="0"
              step="any"
              value={reinvestmentPrice}
              onChange={(event) => setReinvestmentPrice(event.target.value)}
              className={cn(INPUT_CLASS, "font-mono font-normal")}
            />
          </label>
        )}
        <label className={cn(LABEL_CLASS, "flex flex-col gap-1.5")}>
          备注
          <input
            type="text"
            maxLength={500}
            value={note}
            onChange={(event) => setNote(event.target.value)}
            className={cn(INPUT_CLASS, "font-normal")}
          />
        </label>
        {netAmount?.gt(0) && (
          <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] px-3.5 py-3 text-sm">
            <span className="text-[#767E8F]">净分红：</span>
            <span className="font-mono font-semibold text-[#14161A]">
              {netAmount.toString()} {holding.currency || "CNY"}
            </span>
            {type === "reinvest" && parseDecimal(reinvestmentPrice)?.gt(0) && (
              <div className="mt-1 text-xs text-[#767E8F]">
                预计新增{" "}
                <span className="font-mono">{netAmount.div(reinvestmentPrice).toString()}</span> 份
              </div>
            )}
          </div>
        )}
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
          onClick={submit}
          disabled={submitting}
          className={cn(BTN_PRIMARY, "flex-[1.5] sm:flex-none")}
        >
          {submitting ? "提交中..." : "确认"}
        </button>
      </ModalFooter>
    </Modal>
  )
}
