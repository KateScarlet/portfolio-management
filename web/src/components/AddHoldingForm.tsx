import { useState } from "react"
import { LoaderCircle } from "lucide-react"
import {
  AssetId,
  ASSET_DEFINITIONS,
  COMMODITY_CN_SYMBOLS,
  COMMODITY_INTL_SYMBOLS,
  CRYPTO_SYMBOLS,
  type Tag,
} from "../types"
import * as api from "../api"
import { cn } from "../utils"
import TagBadge from "./tags/TagBadge"
import { useToast } from "./toast-context"
import { BTN_PRIMARY, INPUT_CLASS, LABEL_CLASS } from "./ui/styles"

interface AddHoldingFormProps {
  onAddHolding: (holding: Omit<import("../types").Holding, "id">) => Promise<void>
  onClose: () => void
  accounts: import("../types").Account[]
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
  const manualAccounts = accounts.filter((a) => a.managementType !== "api")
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
  const [isFetching, setIsFetching] = useState(false)
  const [currency, setCurrency] = useState("CNY")
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>([])

  const { showToast } = useToast()

  const toggleTag = (id: string) => {
    setSelectedTagIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }

  const handleAdd = async () => {
    if (isManual) {
      try {
        await onAddHolding({
          assetId,
          symbol: "",
          name: name.trim(),
          market: "",
          currency,
          shares: "0",
          price: "0",
          value: "0",
          accountId: selectedAccountId,
          ...(selectedTagIds.length > 0 ? { tagIds: selectedTagIds } : {}),
        })
      } catch (e) {
        showToast(e instanceof Error ? e.message : "录入失败", "error")
        return
      }
    } else {
      if (!symbol) {
        showToast("请输入股票/基金代码", "error")
        return
      }

      setIsFetching(true)
      let data: Awaited<ReturnType<typeof api.fetchPrice>>
      try {
        data = await api.fetchPrice(symbol, market)
      } catch {
        showToast("价格获取失败，请尝试手动录入", "error")
        setIsFetching(false)
        return
      }

      if (!data || !data.price) {
        showToast("价格获取失败，请尝试手动录入", "error")
        setIsFetching(false)
        return
      }

      const authoritativeSymbol = data.symbol || symbol.toUpperCase()
      const targetCurrency =
        market === "US" || market === "CRYPTO" || market === "COMMODITY_INTL"
          ? "USD"
          : market === "HK"
            ? "HKD"
            : "CNY"

      try {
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
      } catch (e) {
        showToast(e instanceof Error ? e.message : "添加持仓失败", "error")
        return
      } finally {
        setIsFetching(false)
      }
    }

    onClose()
  }

  return (
    <div className="flex flex-col gap-4 border-b border-[#EEF0F4] bg-[#FAFBFD] px-4 py-4 sm:px-6 sm:py-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h4 className="text-sm font-semibold text-[#14161A]">添加新资产</h4>
        <div className="grid w-full grid-cols-2 items-center rounded-xl bg-[#EFF1F5] p-0.5 sm:inline-flex sm:w-auto">
          <label
            className={cn(
              "cursor-pointer rounded-[10px] px-3 py-1.5 text-center text-xs font-medium transition-all sm:py-1",
              !isManual
                ? "bg-white text-[#14161A] shadow-xs"
                : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            <input
              type="radio"
              checked={!isManual}
              onChange={() => setIsManual(false)}
              className="sr-only"
            />
            自动获取价格
          </label>
          <label
            className={cn(
              "cursor-pointer rounded-[10px] px-3 py-1.5 text-center text-xs font-medium transition-all sm:py-1",
              isManual ? "bg-white text-[#14161A] shadow-xs" : "text-[#5A6272] hover:text-[#14161A]"
            )}
          >
            <input
              type="radio"
              checked={isManual}
              onChange={() => setIsManual(true)}
              className="sr-only"
            />
            手动录入
          </label>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 md:grid-cols-4 xl:grid-cols-6">
        {!accountId && (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>账户</label>
            <select
              value={selectedAccountId}
              onChange={(e) => setSelectedAccountId(e.target.value)}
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
        <div className="flex flex-col gap-1.5">
          <label className={LABEL_CLASS}>分类</label>
          <select
            value={assetId}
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

        {!isManual ? (
          <>
            <div className="flex flex-col gap-1.5">
              <label className={LABEL_CLASS}>市场</label>
              <select
                value={market}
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
              <label className={LABEL_CLASS}>
                {market === "COMMODITY_CN" || market === "COMMODITY_INTL"
                  ? "商品"
                  : market === "CRYPTO"
                    ? "币种"
                    : "代码"}
              </label>
              {market === "COMMODITY_CN" ? (
                <select
                  value={symbol}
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
                  value={symbol}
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
                  value={symbol}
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
                  type="text"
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
              <label className={LABEL_CLASS}>名称 (选填)</label>
              <input
                type="text"
                placeholder="如: 沪深300"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className={INPUT_CLASS}
              />
            </div>
          </>
        ) : (
          <div className="flex flex-col gap-1.5 md:col-span-2">
            <label className={LABEL_CLASS}>名称</label>
            <input
              type="text"
              placeholder={
                assetId === "commodities"
                  ? "如: 实物黄金 50g"
                  : assetId === "cash"
                    ? "如: 货币基金"
                    : "如: 某理财产品"
              }
              value={name}
              onChange={(e) => setName(e.target.value)}
              className={INPUT_CLASS}
            />
          </div>
        )}

        {isManual && (
          <div className="flex flex-col gap-1.5">
            <label className={LABEL_CLASS}>币种</label>
            <select
              value={currency}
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
        )}

        <div className="flex flex-col justify-end">
          <button
            type="button"
            onClick={handleAdd}
            disabled={isFetching}
            className={cn(BTN_PRIMARY, "h-10 w-full")}
          >
            {isFetching && <LoaderCircle className="h-4 w-4 animate-spin" />}
            {isFetching ? "获取中..." : "确认添加"}
          </button>
        </div>
      </div>

      {tags.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
          <span className="text-xs text-[#767E8F]">初始标签（可选）：</span>
          {tags.map((tg) => (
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
      )}
    </div>
  )
}
