import { type FormEvent, useId, useMemo, useState } from "react"
import { LoaderCircle, Plus } from "lucide-react"
import {
  type Account,
  type AssetId,
  ASSET_DEFINITIONS,
  COMMODITY_CN_SYMBOLS,
  COMMODITY_INTL_SYMBOLS,
  CRYPTO_SYMBOLS,
  type Holding,
  type Tag,
} from "../types"
import * as api from "../api"
import { sortTags } from "../lib/tagAnalytics"
import { cn } from "../utils"
import TagBadge from "./tags/TagBadge"
import { useToast } from "./toast-context"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_GHOST, BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface AddHoldingFormProps {
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onClose: () => void
  accounts: Account[]
  accountId?: string
  tags?: Tag[]
}

export default function AddHoldingForm({
  onAddHolding,
  onClose,
  accounts,
  accountId,
  tags = [],
}: AddHoldingFormProps) {
  const titleId = useId()
  const accountInputId = `${titleId}-account`
  const assetInputId = `${titleId}-asset`
  const marketInputId = `${titleId}-market`
  const symbolInputId = `${titleId}-symbol`
  const nameInputId = `${titleId}-name`
  const currencyInputId = `${titleId}-currency`

  const manualAccounts = useMemo(
    () => accounts.filter((a) => a.managementType !== "api"),
    [accounts]
  )
  const sortedTags = useMemo(() => sortTags(tags), [tags])

  const [selectedAccountId, setSelectedAccountId] = useState(
    accountId || manualAccounts.find((a) => a.isDefault)?.id || manualAccounts[0]?.id || ""
  )
  const [assetId, setAssetId] = useState<AssetId>("stocks")
  const [market, setMarket] = useState<
    "US" | "CN" | "HK" | "FUND" | "COMMODITY_CN" | "COMMODITY_INTL" | "CRYPTO"
  >("US")
  const [symbol, setSymbol] = useState("")
  const [name, setName] = useState("")
  const [isManual, setIsManual] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [currency, setCurrency] = useState("CNY")
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([])

  const { showToast } = useToast()

  const toggleTag = (id: string) => {
    if (submitting) return
    setSelectedTagIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submitting) return

    if (isManual) {
      const trimmedName = name.trim()
      if (!trimmedName) {
        showToast("请输入资产名称", "error")
        return
      }
      setSubmitting(true)
      try {
        await onAddHolding({
          assetId,
          symbol: "",
          name: trimmedName,
          market: "",
          currency,
          shares: "0",
          price: "0",
          value: "0",
          accountId: selectedAccountId,
          ...(selectedTagIds.length > 0 ? { tagIds: selectedTagIds } : {}),
        })
        onClose()
      } catch (e) {
        showToast(e instanceof Error ? e.message : "录入失败", "error")
      } finally {
        setSubmitting(false)
      }
      return
    }

    const trimmedSymbol = symbol.trim()
    if (!trimmedSymbol) {
      const missingMsg =
        market === "COMMODITY_CN" || market === "COMMODITY_INTL"
          ? "请选择商品"
          : market === "CRYPTO"
            ? "请选择币种"
            : "请输入股票/基金代码"
      showToast(missingMsg, "error")
      return
    }

    setSubmitting(true)
    try {
      let data: Awaited<ReturnType<typeof api.fetchPrice>>
      try {
        data = await api.fetchPrice(trimmedSymbol, market)
      } catch {
        showToast("价格获取失败，请尝试手动录入", "error")
        return
      }

      if (!data || !data.price) {
        showToast("价格获取失败，请尝试手动录入", "error")
        return
      }

      const authoritativeSymbol = data.symbol || trimmedSymbol.toUpperCase()
      const fallbackCurrency =
        market === "US" || market === "CRYPTO" || market === "COMMODITY_INTL"
          ? "USD"
          : market === "HK"
            ? "HKD"
            : "CNY"
      const targetCurrency = data.currency?.trim().toUpperCase() || fallbackCurrency

      await onAddHolding({
        assetId,
        symbol: authoritativeSymbol,
        name: name.trim() || data.name || authoritativeSymbol,
        market,
        currency: targetCurrency,
        shares: "0",
        price: String(data.price),
        value: "0",
        accountId: selectedAccountId,
        ...(selectedTagIds.length > 0 ? { tagIds: selectedTagIds } : {}),
      })
      onClose()
    } catch (e) {
      showToast(e instanceof Error ? e.message : "添加持仓失败", "error")
    } finally {
      setSubmitting(false)
    }
  }

  const showAccountSelect = !accountId && manualAccounts.length > 0

  return (
    <Modal
      onClose={onClose}
      closeDisabled={submitting}
      titleId={titleId}
      maxWidthClass="max-w-md"
      backdropAlign="responsive"
    >
      <ModalHeader
        title="录入资产"
        subtitle={isManual ? "手动填写资产名称与计价币种" : "输入代码自动同步实时行情价格"}
        titleId={titleId}
        icon={<Plus className="h-5 w-5" />}
        onClose={onClose}
        closeDisabled={submitting}
      />

      <form onSubmit={(event) => void handleSubmit(event)} className="flex min-h-0 flex-1 flex-col">
        <div className="scrollbar-thin flex-1 space-y-4 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
          <div className="grid grid-cols-2 gap-1 rounded-xl bg-[#EFF1F5] p-1">
            <button
              type="button"
              disabled={submitting}
              onClick={() => setIsManual(false)}
              className={cn(
                "h-9 rounded-lg text-sm font-medium transition-all",
                !isManual
                  ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                  : "text-[#5A6272] hover:text-[#14161A]"
              )}
            >
              自动获取价格
            </button>
            <button
              type="button"
              disabled={submitting}
              onClick={() => setIsManual(true)}
              className={cn(
                "h-9 rounded-lg text-sm font-medium transition-all",
                isManual
                  ? "bg-white text-[#14161A] shadow-[0_1px_2px_rgba(15,23,42,0.06)]"
                  : "text-[#5A6272] hover:text-[#14161A]"
              )}
            >
              手动录入
            </button>
          </div>

          <div className={cn("grid grid-cols-1 gap-3.5", showAccountSelect && "sm:grid-cols-2")}>
            {showAccountSelect && (
              <div className="flex flex-col gap-1.5">
                <label htmlFor={accountInputId} className={LABEL_CLASS}>
                  账户
                </label>
                <select
                  id={accountInputId}
                  value={selectedAccountId}
                  disabled={submitting}
                  onChange={(e) => setSelectedAccountId(e.target.value)}
                  className={INPUT_CLASS}
                >
                  {manualAccounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                      {a.broker ? ` (${a.broker})` : ""}
                    </option>
                  ))}
                </select>
              </div>
            )}
            <div className="flex flex-col gap-1.5">
              <label htmlFor={assetInputId} className={LABEL_CLASS}>
                资产大类
              </label>
              <select
                id={assetInputId}
                value={assetId}
                disabled={submitting}
                onChange={(e) => setAssetId(e.target.value as AssetId)}
                className={INPUT_CLASS}
              >
                {Object.keys(ASSET_DEFINITIONS).map((key) => (
                  <option key={key} value={key}>
                    {ASSET_DEFINITIONS[key as AssetId].name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {!isManual ? (
            <>
              <div className="flex flex-col gap-1.5">
                <label htmlFor={marketInputId} className={LABEL_CLASS}>
                  市场
                </label>
                <select
                  id={marketInputId}
                  value={market}
                  disabled={submitting}
                  onChange={(e) => {
                    const m = e.target.value as
                      | "US"
                      | "CN"
                      | "HK"
                      | "FUND"
                      | "COMMODITY_CN"
                      | "COMMODITY_INTL"
                      | "CRYPTO"
                    setMarket(m)
                    setSymbol("")
                    if (m === "CRYPTO") {
                      setAssetId("crypto")
                    } else if (m === "COMMODITY_CN" || m === "COMMODITY_INTL") {
                      setAssetId("commodities")
                    }
                  }}
                  className={INPUT_CLASS}
                >
                  <option value="US">美股</option>
                  <option value="CN">A股</option>
                  <option value="HK">港股</option>
                  <option value="FUND">场外基金</option>
                  <option value="COMMODITY_CN">商品 (国内)</option>
                  <option value="COMMODITY_INTL">商品 (国际)</option>
                  <option value="CRYPTO">加密货币</option>
                </select>
              </div>
              <div className="flex flex-col gap-1.5">
                <label htmlFor={symbolInputId} className={LABEL_CLASS}>
                  {market === "COMMODITY_CN" || market === "COMMODITY_INTL"
                    ? "商品"
                    : market === "CRYPTO"
                      ? "币种"
                      : "代码"}
                </label>
                {market === "COMMODITY_CN" ? (
                  <select
                    id={symbolInputId}
                    value={symbol}
                    disabled={submitting}
                    onChange={(e) => setSymbol(e.target.value)}
                    className={cn(INPUT_CLASS, "font-mono")}
                  >
                    <option value="">选择商品...</option>
                    {COMMODITY_CN_SYMBOLS.map((c) => (
                      <option key={c.symbol} value={c.symbol}>
                        {c.name} ({c.symbol})
                      </option>
                    ))}
                  </select>
                ) : market === "COMMODITY_INTL" ? (
                  <select
                    id={symbolInputId}
                    value={symbol}
                    disabled={submitting}
                    onChange={(e) => setSymbol(e.target.value)}
                    className={cn(INPUT_CLASS, "font-mono")}
                  >
                    <option value="">选择商品...</option>
                    {COMMODITY_INTL_SYMBOLS.map((c) => (
                      <option key={c.symbol} value={c.symbol}>
                        {c.name} ({c.symbol})
                      </option>
                    ))}
                  </select>
                ) : market === "CRYPTO" ? (
                  <select
                    id={symbolInputId}
                    value={symbol}
                    disabled={submitting}
                    onChange={(e) => setSymbol(e.target.value)}
                    className={cn(INPUT_CLASS, "font-mono")}
                  >
                    <option value="">选择币种...</option>
                    {CRYPTO_SYMBOLS.map((c) => (
                      <option key={c.symbol} value={c.symbol}>
                        {c.name} ({c.symbol})
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    id={symbolInputId}
                    type="text"
                    disabled={submitting}
                    placeholder={
                      market === "US"
                        ? "如 VTI, SPY"
                        : market === "CN"
                          ? "如 510300, 600519"
                          : market === "FUND"
                            ? "如 110011, 161725"
                            : "如 2800, 9988"
                    }
                    value={symbol}
                    onChange={(e) => setSymbol(e.target.value)}
                    className={cn(INPUT_CLASS, "font-mono")}
                  />
                )}
              </div>
              <div className="flex flex-col gap-1.5">
                <label htmlFor={nameInputId} className={LABEL_CLASS}>
                  名称 (选填)
                </label>
                <input
                  id={nameInputId}
                  type="text"
                  disabled={submitting}
                  placeholder="留空则自动使用行情名称"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className={INPUT_CLASS}
                />
              </div>
            </>
          ) : (
            <>
              <div className="flex flex-col gap-1.5">
                <label htmlFor={nameInputId} className={LABEL_CLASS}>
                  名称
                </label>
                <input
                  id={nameInputId}
                  type="text"
                  disabled={submitting}
                  placeholder={
                    assetId === "commodities"
                      ? "如: 实物黄金 50g"
                      : assetId === "cash"
                        ? "如: 货币基金"
                        : assetId === "crypto"
                          ? "如: 冷钱包 BTC"
                          : assetId === "real_estate"
                            ? "如: 自住房产 / 公募REIT"
                            : assetId === "other"
                              ? "如: 增额终身寿 / 私募基金"
                              : "如: 某理财产品"
                  }
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className={INPUT_CLASS}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <label htmlFor={currencyInputId} className={LABEL_CLASS}>
                  币种
                </label>
                <select
                  id={currencyInputId}
                  value={currency}
                  disabled={submitting}
                  onChange={(e) => setCurrency(e.target.value)}
                  className={INPUT_CLASS}
                >
                  <option value="CNY">CNY (人民币)</option>
                  <option value="USD">USD (美元)</option>
                  <option value="HKD">HKD (港币)</option>
                  <option value="EUR">EUR (欧元)</option>
                  <option value="GBP">GBP (英镑)</option>
                  <option value="JPY">JPY (日元)</option>
                </select>
              </div>
            </>
          )}

          {sortedTags.length > 0 && (
            <div className="space-y-1.5">
              <span className={LABEL_CLASS}>初始标签 (选填)</span>
              <div className="flex flex-wrap gap-1.5">
                {sortedTags.map((tg) => (
                  <TagBadge
                    key={tg.id}
                    tag={tg}
                    showGroup
                    size="sm"
                    active={selectedTagIds.includes(tg.id)}
                    onClick={() => toggleTag(tg.id)}
                  />
                ))}
              </div>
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
            type="submit"
            disabled={submitting}
            className={cn(BTN_PRIMARY, "flex-[1.5] sm:flex-none")}
          >
            {submitting && <LoaderCircle className="h-4 w-4 animate-spin" />}
            {submitting ? (isManual ? "提交中..." : "获取中...") : "确认录入"}
          </button>
        </ModalFooter>
      </form>
    </Modal>
  )
}
