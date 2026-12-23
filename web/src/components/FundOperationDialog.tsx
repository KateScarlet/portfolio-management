import { FormEvent, useCallback, useEffect, useId, useMemo, useRef, useState } from "react"
import {
  ArrowDownLeft,
  ArrowLeftRight,
  ArrowUpRight,
  Check,
  Info,
  LoaderCircle,
  MoveRight,
  RefreshCw,
  Repeat2,
} from "lucide-react"
import { AvailableFund, Portfolio } from "../types"
import * as api from "../api"
import { cn, formatCurrencyByCode, toDecimal } from "../utils"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

type OperationType = "transfer_in" | "transfer_out" | "transfer" | "convert"

interface FundOperationDialogProps {
  type: OperationType
  portfolios: Portfolio[]
  availableFunds: AvailableFund[]
  currentPortfolioId: string
  currentCurrency?: string
  onClose: () => void
  onSuccess: () => void
}

const OPERATION_META = {
  transfer_in: {
    title: "转入资金",
    description: "记录一笔外部资金转入，增加当前组合的可用资金",
    icon: ArrowDownLeft,
    iconClass: "bg-emerald-50 text-emerald-700",
  },
  transfer_out: {
    title: "转出资金",
    description: "从当前组合提取资金，可用资金将相应减少",
    icon: ArrowUpRight,
    iconClass: "bg-red-50 text-red-600",
  },
  transfer: {
    title: "划转资金",
    description: "在投资组合之间移动资金，不影响整体资产总额",
    icon: Repeat2,
    iconClass: "bg-[#F1F3F6] text-[#14161A]",
  },
  convert: {
    title: "货币转换",
    description: "按指定汇率将一种可用货币兑换为另一种货币",
    icon: ArrowLeftRight,
    iconClass: "bg-sky-50 text-sky-700",
  },
} satisfies Record<OperationType, object>

const CURRENCIES = ["CNY", "USD", "HKD", "EUR", "GBP", "JPY"]

function parseDecimalInput(value: string) {
  try {
    const parsed = toDecimal(value)
    return parsed.isFinite() && !parsed.isNaN() ? parsed : null
  } catch {
    return null
  }
}

export default function FundOperationDialog({
  type,
  portfolios,
  availableFunds,
  currentPortfolioId,
  currentCurrency,
  onClose,
  onSuccess,
}: FundOperationDialogProps) {
  const titleId = useId()
  const otherPortfolios = useMemo(
    () => portfolios.filter((portfolio) => portfolio.id !== currentPortfolioId),
    [portfolios, currentPortfolioId]
  )
  const currentPortfolio = portfolios.find((portfolio) => portfolio.id === currentPortfolioId)
  const availableCurrencies = [...new Set(availableFunds.map((fund) => fund.currency))]
  const usesAvailableCurrencies = type !== "transfer_in"
  const currencyOptions = usesAvailableCurrencies ? availableCurrencies : CURRENCIES
  const initialCurrency =
    currentCurrency && currencyOptions.includes(currentCurrency)
      ? currentCurrency
      : currencyOptions[0] || ""

  const [currency, setCurrency] = useState(initialCurrency)
  const [amount, setAmount] = useState("")
  const [note, setNote] = useState("")
  const [targetPortfolioId, setTargetPortfolioId] = useState(
    type === "transfer" && otherPortfolios.length > 0 ? otherPortfolios[0].id : ""
  )
  const [toCurrency, setToCurrency] = useState(
    type === "convert" ? CURRENCIES.find((item) => item !== initialCurrency) || "" : ""
  )
  const [toAmount, setToAmount] = useState("")
  const [exchangeRate, setExchangeRate] = useState("")
  const [fetchingRate, setFetchingRate] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [formError, setFormError] = useState("")

  const { showToast } = useToast()
  const meta = OPERATION_META[type]
  const OperationIcon = meta.icon
  const availableBalance = availableFunds.find((fund) => fund.currency === currency)?.amount
  const amountValue = parseDecimalInput(amount)
  const toAmountValue = parseDecimalInput(toAmount)
  const rateValue = parseDecimalInput(exchangeRate)
  const hasInsufficientBalance = Boolean(
    usesAvailableCurrencies &&
    amountValue?.isPositive() &&
    availableBalance &&
    amountValue.gt(availableBalance)
  )
  const selectedTarget = otherPortfolios.find((portfolio) => portfolio.id === targetPortfolioId)
  const hasNoSourceFunds = usesAvailableCurrencies && currencyOptions.length === 0
  const hasNoTargetPortfolio = type === "transfer" && otherPortfolios.length === 0

  const rateRequestIdRef = useRef(0)
  const amountRef = useRef(amount)

  useEffect(() => {
    amountRef.current = amount
  }, [amount])

  useEffect(() => {
    return () => {
      rateRequestIdRef.current += 1
    }
  }, [])

  const updateConvertedAmount = (nextAmount: string, nextRate: string) => {
    const parsedAmount = parseDecimalInput(nextAmount)
    const parsedRate = parseDecimalInput(nextRate)
    setToAmount(
      parsedAmount?.isPositive() && parsedRate?.isPositive()
        ? parsedAmount.times(parsedRate).toString()
        : ""
    )
  }

  const fetchRate = useCallback(async () => {
    if (type !== "convert" || !currency || !toCurrency || currency === toCurrency) return
    const requestId = ++rateRequestIdRef.current
    setFetchingRate(true)
    setFormError("")
    try {
      const res = await api.fetchExchangeRate(`${currency}${toCurrency}`)
      if (requestId !== rateRequestIdRef.current) return
      if (res?.rate) {
        setExchangeRate(res.rate)
        updateConvertedAmount(amountRef.current, res.rate)
      } else {
        setFormError("暂时无法获取该币种的汇率，请手动输入")
      }
    } catch {
      if (requestId !== rateRequestIdRef.current) return
      setFormError("汇率获取失败，请稍后重试或手动输入")
    } finally {
      if (requestId === rateRequestIdRef.current) {
        setFetchingRate(false)
      }
    }
  }, [type, currency, toCurrency])

  const handleAmountChange = (value: string) => {
    setAmount(value)
    setFormError("")
    if (type === "convert") updateConvertedAmount(value, exchangeRate)
  }

  const handleRateChange = (value: string) => {
    setExchangeRate(value)
    setFormError("")
    updateConvertedAmount(amount, value)
  }

  const handleToAmountChange = (value: string) => {
    setToAmount(value)
    setFormError("")
    const parsedAmount = parseDecimalInput(amount)
    const parsedTargetAmount = parseDecimalInput(value)
    if (parsedAmount?.isPositive() && parsedTargetAmount?.isPositive()) {
      setExchangeRate(parsedTargetAmount.div(parsedAmount).toString())
    }
  }

  const handleSourceCurrencyChange = (value: string) => {
    rateRequestIdRef.current += 1
    setFetchingRate(false)
    setCurrency(value)
    setFormError("")
    if (value === toCurrency) {
      setToCurrency(CURRENCIES.find((item) => item !== value) || "")
    }
    setExchangeRate("")
    setToAmount("")
  }

  const handleTargetCurrencyChange = (value: string) => {
    rateRequestIdRef.current += 1
    setFetchingRate(false)
    setToCurrency(value)
    setFormError("")
    setExchangeRate("")
    setToAmount("")
  }

  const handleSwap = () => {
    if (!availableCurrencies.includes(toCurrency)) return
    rateRequestIdRef.current += 1
    setFetchingRate(false)
    setCurrency(toCurrency)
    setToCurrency(currency)
    setAmount(toAmount)
    setToAmount(amount)
    setFormError("")
    const rate = parseDecimalInput(exchangeRate)
    setExchangeRate(rate?.isPositive() ? toDecimal(1).div(rate).toString() : "")
  }

  const setAmountByRatio = (ratio: number) => {
    if (!availableBalance) return
    const nextAmount = toDecimal(availableBalance).times(ratio).toString()
    handleAmountChange(nextAmount)
  }

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setFormError("")

    if (!amountValue?.isPositive()) {
      setFormError("请输入大于 0 的金额")
      return
    }
    if (hasInsufficientBalance) {
      setFormError(`金额不能超过可用余额 ${formatCurrencyByCode(availableBalance!, currency)}`)
      return
    }
    if (type === "transfer" && !targetPortfolioId) {
      setFormError("请选择目标组合")
      return
    }
    if (type === "convert" && (!toAmountValue?.isPositive() || !rateValue?.isPositive())) {
      setFormError("请填写有效的目标金额和汇率")
      return
    }

    setSubmitting(true)
    try {
      switch (type) {
        case "transfer_in":
          await api.transferInFunds(currentPortfolioId, currency, amount, note.trim())
          break
        case "transfer_out":
          await api.transferOutFunds(currentPortfolioId, currency, amount, note.trim())
          break
        case "transfer":
          await api.transferBetweenFunds(
            currentPortfolioId,
            currency,
            amount,
            targetPortfolioId,
            note.trim()
          )
          break
        case "convert":
          await api.convertCurrency(
            currentPortfolioId,
            currency,
            toCurrency,
            amount,
            toAmount,
            exchangeRate
          )
          break
      }
      showToast(`${meta.title}成功`, "success")
      onSuccess()
      onClose()
    } catch (error) {
      setFormError(error instanceof Error ? error.message : "操作失败，请稍后重试")
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal
      onClose={onClose}
      closeDisabled={submitting}
      titleId={titleId}
      maxWidthClass="max-w-lg"
      backdropAlign="responsive"
      panelClassName="sm:max-h-[min(760px,92vh)]"
    >
      <ModalHeader
        title={meta.title}
        subtitle={meta.description}
        titleId={titleId}
        icon={<OperationIcon className="h-5 w-5" />}
        iconClassName={meta.iconClass}
        onClose={onClose}
        closeDisabled={submitting}
        closeLabel={`关闭${meta.title}`}
      />

      <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col">
        <div className="scrollbar-thin flex-1 space-y-5 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
          {currentPortfolio && (
            <div className="flex items-center justify-between rounded-xl border border-[#EEF0F4] bg-[#FAFBFD] px-3.5 py-3">
              <span className="text-xs text-[#767E8F]">当前组合</span>
              <span className="max-w-[65%] truncate text-sm font-medium text-[#14161A]">
                {currentPortfolio.name}
              </span>
            </div>
          )}

          {hasNoSourceFunds && (
            <div className="flex gap-2.5 rounded-xl border border-amber-200/80 bg-amber-50 px-3.5 py-3 text-xs leading-5 text-amber-800">
              <Info className="mt-0.5 h-4 w-4 shrink-0" />
              当前组合暂无可用资金，请先转入资金后再进行此操作。
            </div>
          )}

          {type === "convert" ? (
            <div className="space-y-4">
              <div className="grid grid-cols-[1fr_auto_1fr] items-end gap-2">
                <div className="space-y-1.5">
                  <label htmlFor={`${titleId}-source-currency`} className={LABEL_CLASS}>
                    卖出币种
                  </label>
                  <select
                    id={`${titleId}-source-currency`}
                    value={currency}
                    onChange={(event) => handleSourceCurrencyChange(event.target.value)}
                    disabled={hasNoSourceFunds}
                    className={INPUT_CLASS}
                  >
                    {currencyOptions.length === 0 ? (
                      <option value="">暂无可用币种</option>
                    ) : (
                      currencyOptions
                        .filter((item) => item !== toCurrency)
                        .map((item) => (
                          <option key={item} value={item}>
                            {item}
                          </option>
                        ))
                    )}
                  </select>
                </div>
                <button
                  type="button"
                  onClick={handleSwap}
                  disabled={!availableCurrencies.includes(toCurrency)}
                  className="mb-0.5 flex h-9 w-9 items-center justify-center rounded-full border border-[#DCE0E8] bg-white text-[#5A6272] transition hover:border-[#BFC6D2] hover:bg-[#F8F9FB] hover:text-[#14161A] disabled:cursor-not-allowed disabled:opacity-35"
                  title={
                    availableCurrencies.includes(toCurrency)
                      ? "互换币种"
                      : "目标币种没有可用资金，无法互换"
                  }
                  aria-label="互换源币种与目标币种"
                >
                  <ArrowLeftRight className="h-4 w-4" />
                </button>
                <div className="space-y-1.5">
                  <label htmlFor={`${titleId}-target-currency`} className={LABEL_CLASS}>
                    买入币种
                  </label>
                  <select
                    id={`${titleId}-target-currency`}
                    value={toCurrency}
                    onChange={(event) => handleTargetCurrencyChange(event.target.value)}
                    className={INPUT_CLASS}
                  >
                    {CURRENCIES.filter((item) => item !== currency).map((item) => (
                      <option key={item} value={item}>
                        {item}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="rounded-2xl border border-[#E6E9EF] bg-[#FAFBFD] p-4">
                <AmountField
                  id={`${titleId}-amount`}
                  label="卖出金额"
                  currency={currency}
                  value={amount}
                  onChange={handleAmountChange}
                  invalid={hasInsufficientBalance}
                  disabled={hasNoSourceFunds}
                />
                <BalanceAndRatios
                  currency={currency}
                  balance={availableBalance}
                  onRatio={setAmountByRatio}
                />

                <div className="my-4 flex items-center gap-3">
                  <div className="h-px flex-1 bg-[#E6E9EF]" />
                  <MoveRight className="h-4 w-4 text-[#9AA2B1]" />
                  <div className="h-px flex-1 bg-[#E6E9EF]" />
                </div>

                <AmountField
                  id={`${titleId}-target-amount`}
                  label="预计获得"
                  currency={toCurrency}
                  value={toAmount}
                  onChange={handleToAmountChange}
                />
              </div>

              <div className="space-y-1.5">
                <div className="flex items-center justify-between gap-3">
                  <label htmlFor={`${titleId}-rate`} className={LABEL_CLASS}>
                    兑换汇率
                  </label>
                  <button
                    type="button"
                    onClick={fetchRate}
                    disabled={fetchingRate || hasNoSourceFunds}
                    className="inline-flex items-center gap-1.5 text-xs font-medium text-sky-700 transition hover:text-sky-900 disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    <RefreshCw className={`h-3.5 w-3.5 ${fetchingRate ? "animate-spin" : ""}`} />
                    {fetchingRate ? "正在获取" : "获取最新汇率"}
                  </button>
                </div>
                <div className="relative">
                  <input
                    id={`${titleId}-rate`}
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="any"
                    value={exchangeRate}
                    onChange={(event) => handleRateChange(event.target.value)}
                    placeholder="0.0000"
                    className={cn(INPUT_CLASS, "h-11 pr-28 font-mono sm:pr-32")}
                  />
                  <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-[#767E8F]">
                    1 {currency} = ? {toCurrency}
                  </span>
                </div>
              </div>
            </div>
          ) : (
            <div className="space-y-5">
              <div className="space-y-1.5">
                <label htmlFor={`${titleId}-currency`} className={LABEL_CLASS}>
                  币种
                </label>
                <select
                  id={`${titleId}-currency`}
                  value={currency}
                  onChange={(event) => handleSourceCurrencyChange(event.target.value)}
                  disabled={hasNoSourceFunds}
                  className={cn(INPUT_CLASS, "h-11")}
                >
                  {currencyOptions.length === 0 ? (
                    <option value="">暂无可用币种</option>
                  ) : (
                    currencyOptions.map((item) => (
                      <option key={item} value={item}>
                        {item}
                      </option>
                    ))
                  )}
                </select>
              </div>

              <div className="space-y-2">
                <AmountField
                  id={`${titleId}-amount`}
                  label={type === "transfer_in" ? "转入金额" : "操作金额"}
                  currency={currency}
                  value={amount}
                  onChange={handleAmountChange}
                  invalid={hasInsufficientBalance}
                  disabled={hasNoSourceFunds}
                />
                {usesAvailableCurrencies && (
                  <BalanceAndRatios
                    currency={currency}
                    balance={availableBalance}
                    onRatio={setAmountByRatio}
                  />
                )}
              </div>

              {type === "transfer" && (
                <div className="space-y-1.5">
                  <label htmlFor={`${titleId}-target-portfolio`} className={LABEL_CLASS}>
                    转入组合
                  </label>
                  <select
                    id={`${titleId}-target-portfolio`}
                    value={targetPortfolioId}
                    onChange={(event) => setTargetPortfolioId(event.target.value)}
                    disabled={hasNoTargetPortfolio}
                    className={cn(INPUT_CLASS, "h-11")}
                  >
                    {hasNoTargetPortfolio ? (
                      <option value="">暂无其他投资组合</option>
                    ) : (
                      otherPortfolios.map((portfolio) => (
                        <option key={portfolio.id} value={portfolio.id}>
                          {portfolio.name}
                        </option>
                      ))
                    )}
                  </select>
                  {hasNoTargetPortfolio && (
                    <p className="text-xs text-amber-700">请先创建另一个投资组合再进行划转。</p>
                  )}
                </div>
              )}

              <div className="space-y-1.5">
                <div className="flex items-center justify-between">
                  <label htmlFor={`${titleId}-note`} className={LABEL_CLASS}>
                    备注
                  </label>
                  <span className="text-[11px] text-[#9AA2B1]">选填</span>
                </div>
                <input
                  id={`${titleId}-note`}
                  type="text"
                  value={note}
                  onChange={(event) => setNote(event.target.value)}
                  maxLength={100}
                  placeholder="例如：月度入金、生活备用金"
                  className={cn(INPUT_CLASS, "h-11")}
                />
              </div>
            </div>
          )}

          {formError && (
            <div
              role="alert"
              className="flex gap-2 rounded-xl border border-red-200/70 bg-red-50 px-3.5 py-3 text-xs leading-5 text-red-700"
            >
              <Info className="mt-0.5 h-4 w-4 shrink-0" />
              {formError}
            </div>
          )}

          {amountValue?.isPositive() && !hasInsufficientBalance && (
            <div className="flex items-start gap-2.5 rounded-xl border border-[#E6E9EF] bg-[#FAFBFD] px-3.5 py-3">
              <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
              <div className="min-w-0 text-xs leading-5 text-[#5A6272]">
                {type === "convert" ? (
                  <>
                    将 {formatCurrencyByCode(amount, currency)} 兑换为约{" "}
                    <strong className="font-mono font-semibold text-[#14161A]">
                      {toAmountValue?.isPositive()
                        ? formatCurrencyByCode(toAmount, toCurrency)
                        : `— ${toCurrency}`}
                    </strong>
                  </>
                ) : type === "transfer" ? (
                  <>
                    {formatCurrencyByCode(amount, currency)} 将划转至{" "}
                    <strong className="font-semibold text-[#14161A]">
                      {selectedTarget?.name || "目标组合"}
                    </strong>
                  </>
                ) : (
                  <>
                    当前组合可用资金将
                    {type === "transfer_in" ? "增加" : "减少"}{" "}
                    <strong className="font-mono font-semibold text-[#14161A]">
                      {formatCurrencyByCode(amount, currency)}
                    </strong>
                  </>
                )}
              </div>
            </div>
          )}
        </div>

        <ModalFooter className="gap-3">
          <button
            type="button"
            onClick={onClose}
            disabled={submitting}
            className={cn(BTN_GHOST, "h-10 flex-1 sm:flex-none")}
          >
            取消
          </button>
          <button
            type="submit"
            disabled={submitting || hasNoSourceFunds || hasNoTargetPortfolio}
            className={cn(BTN_PRIMARY, "h-10 flex-[1.5] px-5 sm:flex-none")}
          >
            {submitting && <LoaderCircle className="h-4 w-4 animate-spin" />}
            {submitting ? "处理中…" : "确认"}
          </button>
        </ModalFooter>
      </form>
    </Modal>
  )
}

function AmountField({
  id,
  label,
  currency,
  value,
  onChange,
  invalid = false,
  disabled = false,
}: {
  id: string
  label: string
  currency: string
  value: string
  onChange: (value: string) => void
  invalid?: boolean
  disabled?: boolean
}) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className={LABEL_CLASS}>
        {label}
      </label>
      <div className="relative">
        <input
          id={id}
          type="number"
          inputMode="decimal"
          min="0"
          step="any"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          disabled={disabled}
          aria-invalid={invalid}
          placeholder="0.00"
          className={cn(
            INPUT_CLASS,
            "h-11 pr-16 font-mono text-base",
            invalid && "border-red-400 focus:border-red-500 focus:ring-red-500/10"
          )}
        />
        <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs font-medium text-[#767E8F]">
          {currency}
        </span>
      </div>
    </div>
  )
}

function BalanceAndRatios({
  currency,
  balance,
  onRatio,
}: {
  currency: string
  balance?: string
  onRatio: (ratio: number) => void
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
      <p className="text-[11px] text-[#767E8F]">
        可用余额{" "}
        <span className="font-mono font-medium text-[#374151]">
          {balance ? formatCurrencyByCode(balance, currency) : `— ${currency}`}
        </span>
      </p>
      {balance && (
        <div className="flex items-center gap-1">
          {[
            [0.25, "25%"],
            [0.5, "50%"],
            [1, "全部"],
          ].map(([ratio, label]) => (
            <button
              key={label}
              type="button"
              onClick={() => onRatio(Number(ratio))}
              className="rounded-md bg-[#EFF1F5] px-2 py-1 text-[10px] font-medium text-[#4B5262] transition hover:bg-[#E2E6ED] hover:text-[#14161A]"
            >
              {label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
