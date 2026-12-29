import { useState, useEffect, useCallback, useMemo, useRef } from "react"
import React from "react"
import Decimal from "decimal.js"
import {
  ChevronDown,
  ChevronRight,
  Cloud,
  Eye,
  EyeOff,
  LoaderCircle,
  Lock,
  Plus,
} from "lucide-react"
import {
  Account,
  ASSET_DEFINITIONS,
  Holding,
  HoldingWithAccount,
  Portfolio,
  ColorScheme,
  type Tag,
} from "../types"
import {
  cn,
  formatCurrencyByCode,
  formatPrice,
  formatShares,
  formatPercent,
  getProfitColor,
  toDecimal,
} from "../utils"
import * as api from "../api"
import { useMediaQuery } from "../hooks/useMediaQuery"
import AddHoldingForm from "./AddHoldingForm"
import BuyModal from "./BuyModal"
import SellModal from "./SellModal"
import ConfirmDialog from "./ConfirmDialog"
import AssetIcon from "./AssetIcon"
import HoldingTagModal from "./tags/HoldingTagModal"
import TagBadge from "./tags/TagBadge"
import HoldingsToolbar from "./holdings/HoldingsToolbar"
import {
  DEFAULT_HOLDINGS_FILTER,
  HoldingsFilterState,
  extractHoldingsFilterOptions,
  filterAndSortHoldings,
  hasActiveHoldingsFilter,
  summarizeHoldings,
} from "./holdings/query"
import { useToast } from "./toast-context"
import {
  ACTION_PILL,
  ACTION_PILL_DANGER,
  BADGE_BUY,
  BADGE_CURRENCY,
  BADGE_NEUTRAL,
  BADGE_SELL,
  BTN_PRIMARY,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  SECTION_TITLE_CLASS,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "./ui/styles"

interface Props {
  selectedAccount: Account | null
  colorScheme: ColorScheme
  portfolios: Portfolio[]
  currentPortfolio: Portfolio | null
  accounts: Account[]
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onRefreshAvailableFunds: () => Promise<void>
  onHoldingsChange?: () => Promise<void>
  refreshNonce?: number
  displayCurrency?: string
  exchangeRates?: Record<string, string>
  tags?: Tag[]
  onSaveHoldingTags?: (portfolioId: string, holdingId: string, tagIds: string[]) => Promise<void>
  onQuickCreateTag?: (payload: { name: string; groupName?: string; color?: string }) => Promise<Tag>
}

export default function AccountView({
  selectedAccount,
  colorScheme,
  portfolios: _portfolios,
  currentPortfolio,
  accounts,
  onAddHolding,
  onRefreshAvailableFunds,
  onHoldingsChange,
  refreshNonce = 0,
  displayCurrency = "CNY",
  exchangeRates = {},
  tags = [],
  onSaveHoldingTags,
  onQuickCreateTag,
}: Props) {
  const { showToast } = useToast()
  const isDesktop = useMediaQuery("(min-width: 768px)")
  const [holdings, setHoldings] = useState<HoldingWithAccount[] | null>(null)
  const [filter, setFilter] = useState<HoldingsFilterState>(DEFAULT_HOLDINGS_FILTER)
  const [managementFilter, setManagementFilter] = useState<"all" | "manual" | "api">("all")
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [isAdding, setIsAdding] = useState(false)

  const accountTypeMap = useMemo(() => {
    const map = new Map<string, "manual" | "api">()
    for (const a of accounts) {
      map.set(a.id, a.managementType === "api" ? "api" : "manual")
    }
    return map
  }, [accounts])

  const isHoldingAPIManaged = useCallback(
    (h: HoldingWithAccount) =>
      h.accountManagementType === "api" || accountTypeMap.get(h.accountId) === "api",
    [accountTypeMap]
  )
  const isSelectedAccountAPI = selectedAccount?.managementType === "api"
  const hasAnyAPIAccount = useMemo(
    () => accounts.some((a) => a.managementType === "api"),
    [accounts]
  )
  const [buyingHolding, setBuyingHolding] = useState<HoldingWithAccount | null>(null)
  const [sellingHolding, setSellingHolding] = useState<HoldingWithAccount | null>(null)
  const [deletingHolding, setDeletingHolding] = useState<HoldingWithAccount | null>(null)
  const [taggingHolding, setTaggingHolding] = useState<HoldingWithAccount | null>(null)
  const [showHidden, setShowHidden] = useState(false)
  const [togglingHiddenId, setTogglingHiddenId] = useState<string | null>(null)

  const selectedAccountId = selectedAccount?.id
  const activeAccountIdRef = useRef<string | undefined>(selectedAccountId)
  const holdingsReqSeqRef = useRef(0)

  const loadHoldings = useCallback(async () => {
    const accountId = selectedAccountId
    const reqSeq = ++holdingsReqSeqRef.current
    try {
      const data = await api.fetchAccountViewHoldings(undefined, accountId, true)
      if (activeAccountIdRef.current !== accountId || reqSeq !== holdingsReqSeqRef.current) return
      setHoldings(data)
    } catch (e) {
      if (activeAccountIdRef.current !== accountId || reqSeq !== holdingsReqSeqRef.current) return
      console.error("Failed to load account holdings", e)
      showToast(e instanceof Error ? e.message : "加载账户持仓失败", "error")
      setHoldings([])
    }
  }, [selectedAccountId, showToast])

  useEffect(() => {
    activeAccountIdRef.current = selectedAccountId
    const reqSeq = ++holdingsReqSeqRef.current
    if (refreshNonce < 0) return
    let cancelled = false
    api
      .fetchAccountViewHoldings(undefined, selectedAccountId, true)
      .then((data) => {
        if (
          !cancelled &&
          activeAccountIdRef.current === selectedAccountId &&
          reqSeq === holdingsReqSeqRef.current
        ) {
          setHoldings(data)
        }
      })
      .catch((e) => {
        if (
          !cancelled &&
          activeAccountIdRef.current === selectedAccountId &&
          reqSeq === holdingsReqSeqRef.current
        ) {
          showToast(e instanceof Error ? e.message : "加载账户持仓失败", "error")
          setHoldings([])
        }
      })
    return () => {
      cancelled = true
    }
  }, [selectedAccountId, showToast, refreshNonce])

  const handleToggleHidden = useCallback(
    async (h: HoldingWithAccount, nextHidden: boolean) => {
      if (!h.portfolioId || togglingHiddenId) return
      setTogglingHiddenId(h.id)
      try {
        await api.updateHolding(h.portfolioId, h.id, { hidden: nextHidden })
        await loadHoldings()
        await onHoldingsChange?.()
        await onRefreshAvailableFunds()
        const label = h.symbol || h.name || "该资产"
        showToast(
          nextHidden ? `已隐藏 ${label}，不计入总资产与统计` : `已恢复显示 ${label}`,
          "success"
        )
      } catch (e) {
        showToast(
          e instanceof Error ? e.message : nextHidden ? "隐藏资产失败" : "恢复显示失败",
          "error"
        )
      } finally {
        setTogglingHiddenId(null)
      }
    },
    [togglingHiddenId, loadHoldings, onHoldingsChange, onRefreshAvailableFunds, showToast]
  )

  const handleAddHolding = useCallback(
    async (h: Omit<Holding, "id">) => {
      await onAddHolding(h)
      await loadHoldings()
      await onRefreshAvailableFunds()
    },
    [onAddHolding, loadHoldings, onRefreshAvailableFunds]
  )

  const handleBuyConfirm = useCallback(async () => {
    await loadHoldings()
    await onRefreshAvailableFunds()
    await onHoldingsChange?.()
  }, [loadHoldings, onRefreshAvailableFunds, onHoldingsChange])

  const handleSellConfirm = useCallback(async () => {
    await loadHoldings()
    await onRefreshAvailableFunds()
    await onHoldingsChange?.()
  }, [loadHoldings, onRefreshAvailableFunds, onHoldingsChange])

  const handleFilterChange = useCallback((patch: Partial<HoldingsFilterState>) => {
    setFilter((prev) => ({ ...prev, ...patch }))
  }, [])

  const handleResetFilter = useCallback(() => {
    setFilter(DEFAULT_HOLDINGS_FILTER)
  }, [])

  const visibleHoldings = useMemo(() => (holdings || []).filter((h) => !h.hidden), [holdings])
  const hiddenHoldings = useMemo(
    () => (holdings || []).filter((h) => Boolean(h.hidden)),
    [holdings]
  )

  const filterOptions = useMemo(
    () => extractHoldingsFilterOptions(visibleHoldings, accounts),
    [visibleHoldings, accounts]
  )
  const effectiveFilter = useMemo<HoldingsFilterState>(
    () => ({
      ...filter,
      currency: filterOptions.currencies.includes(filter.currency) ? filter.currency : "all",
      tagId:
        filter.tagId === "all" ||
        filter.tagId === "__untagged__" ||
        tags.some((t) => t.id === filter.tagId)
          ? filter.tagId
          : "all",
    }),
    [filter, filterOptions.currencies, tags]
  )
  const filteredHoldings = useMemo(() => {
    const base = filterAndSortHoldings(
      visibleHoldings,
      effectiveFilter,
      displayCurrency,
      exchangeRates
    )
    if (selectedAccount || managementFilter === "all") return base
    return base.filter((h) => {
      const isAPI = isHoldingAPIManaged(h)
      return managementFilter === "api" ? isAPI : !isAPI
    })
  }, [
    visibleHoldings,
    effectiveFilter,
    displayCurrency,
    exchangeRates,
    selectedAccount,
    managementFilter,
    isHoldingAPIManaged,
  ])
  const filteredSummary = useMemo(
    () => summarizeHoldings(filteredHoldings, displayCurrency, exchangeRates),
    [filteredHoldings, displayCurrency, exchangeRates]
  )
  const isFiltered = hasActiveHoldingsFilter(effectiveFilter)

  // Group holdings by account when viewing all accounts
  const showGrouped = !selectedAccount && filteredHoldings.length > 0
  const accountGroups = showGrouped
    ? (() => {
        const groups = new Map<
          string,
          { key: string; accountName: string; holdings: HoldingWithAccount[] }
        >()
        for (const h of filteredHoldings) {
          const key = h.accountId || "unassigned"
          const accountName = h.accountName || "未分配"
          const group = groups.get(key)
          if (group) group.holdings.push(h)
          else groups.set(key, { key, accountName, holdings: [h] })
        }
        return Array.from(groups.values())
      })()
    : []

  const renderHoldingRow = (h: HoldingWithAccount) => {
    const def = ASSET_DEFINITIONS[h.assetId]
    const isExpanded = expandedId === h.id
    const value = toDecimal(h.value)
    const cost = toDecimal(h.cost)
    const profit = value.minus(cost)
    const returnRate = cost.gt(0) ? profit.div(cost) : new Decimal(0)
    const profitColor = profit.isZero()
      ? "text-[#767E8F]"
      : getProfitColor(profit.gt(0), colorScheme)
    const hasCost = Boolean(h.cost && !cost.isZero())
    const hasDividends = toDecimal(h.totalDividends || "0").gt(0)
    const hasActivity =
      (h.lots && h.lots.length > 0) || !value.isZero() || !cost.isZero() || hasDividends

    return (
      <React.Fragment key={h.id}>
        <tr
          className={cn(TABLE_ROW_CLASS, "group cursor-pointer")}
          onClick={() => setExpandedId(isExpanded ? null : h.id)}
        >
          <td className="px-6 py-4">
            <div className="flex items-center gap-2.5">
              {isExpanded ? (
                <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[#767E8F]" />
              ) : (
                <ChevronRight className="h-3.5 w-3.5 shrink-0 text-[#BFC6D2] transition-colors group-hover:text-[#767E8F]" />
              )}
              <AssetIcon assetId={h.assetId} />
              <p className="whitespace-nowrap text-sm font-medium text-[#14161A]">{def.name}</p>
            </div>
          </td>
          <td className="px-6 py-4">
            {h.symbol ? (
              <div>
                <p className="flex items-center gap-2 font-mono text-sm font-medium text-[#14161A]">
                  {h.symbol}
                  {h.lots && h.lots.length > 0 && (
                    <span className={cn(BADGE_NEUTRAL, "font-sans text-[10px]")}>
                      {h.lots.length} 笔
                    </span>
                  )}
                </p>
                <div className="mt-1 flex items-center gap-1.5">
                  <p className="max-w-37.5 truncate text-[11px] text-[#767E8F]" title={h.name}>
                    {h.name}
                  </p>
                  <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
                </div>
              </div>
            ) : (
              <div className="flex items-center gap-2">
                <p className="text-sm font-medium text-[#14161A]">{h.name || "手工资产"}</p>
                {h.lots && h.lots.length > 0 && (
                  <span className={cn(BADGE_NEUTRAL, "text-[10px]")}>{h.lots.length} 笔</span>
                )}
                <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
              </div>
            )}
            {h.tags && h.tags.length > 0 && (
              <div className="mt-1.5 flex max-w-60 flex-wrap gap-1">
                {h.tags.map((tg) => (
                  <TagBadge
                    key={tg.id}
                    tag={tg}
                    onClick={
                      tags.length > 0
                        ? () =>
                            setFilter((prev) => ({
                              ...prev,
                              tagId: prev.tagId === tg.id ? "all" : tg.id,
                            }))
                        : undefined
                    }
                  />
                ))}
              </div>
            )}
          </td>
          {!selectedAccount && (
            <td className="px-6 py-4">
              <div className="inline-flex items-center gap-1.5">
                <span className={BADGE_NEUTRAL}>{h.accountName || "未分配"}</span>
                {isHoldingAPIManaged(h) && (
                  <span className="inline-flex items-center gap-0.5 rounded-full bg-indigo-50 px-1.5 py-0.5 text-[10px] font-medium text-indigo-700">
                    <Cloud className="h-2.5 w-2.5" /> API
                  </span>
                )}
              </div>
            </td>
          )}
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            {toDecimal(h.shares).gt(0) ? (
              <div>
                <p>
                  {formatPrice(toDecimal(h.value).div(h.shares).toString(), h.currency || "CNY")}
                </p>
                <p className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</p>
              </div>
            ) : (
              <span className="text-xs text-[#9AA2B1]">-</span>
            )}
          </td>
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            {hasCost || hasDividends ? (
              <div>
                <p className="privacy-sensitive">
                  {hasCost ? formatCurrencyByCode(h.cost, h.currency || "CNY") : "-"}
                </p>
                {hasDividends && (
                  <p className="text-[11px] text-amber-700">
                    累计分红{" "}
                    <span className="privacy-sensitive">
                      {formatCurrencyByCode(h.totalDividends || "0", h.currency || "CNY")}
                    </span>
                  </p>
                )}
              </div>
            ) : (
              <span className="text-xs text-[#9AA2B1]">-</span>
            )}
          </td>
          <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
            <div>
              <p className={cn("privacy-sensitive font-medium", profitColor)}>
                {profit.gt(0) ? "+" : ""}
                {formatCurrencyByCode(profit.toString(), h.currency || "CNY")}
              </p>
              {cost.gt(0) ? (
                <p className={cn("text-[11px]", profitColor)}>
                  {profit.gt(0) ? "+" : ""}
                  {formatPercent(returnRate.toNumber())}
                </p>
              ) : hasActivity ? (
                <p className="text-[11px] text-emerald-600">
                  已回本
                  {cost.isNegative() ? (
                    <span className="privacy-sensitive">
                      {" · 净回收 "}
                      {formatCurrencyByCode(cost.abs().toString(), h.currency || "CNY")}
                    </span>
                  ) : (
                    ""
                  )}
                </p>
              ) : (
                <p className="text-[11px] text-[#9AA2B1]">-</p>
              )}
            </div>
          </td>
          <td className="privacy-sensitive px-6 py-4 text-right font-mono text-sm font-semibold text-[#14161A]">
            {formatCurrencyByCode(h.value, h.currency || "CNY")}
          </td>
          <td
            className="whitespace-nowrap px-6 py-4 text-right"
            onClick={(e) => e.stopPropagation()}
          >
            {isHoldingAPIManaged(h) ? (
              <div className="inline-flex items-center gap-1">
                {onSaveHoldingTags && h.portfolioId && (
                  <button
                    type="button"
                    onClick={() => setTaggingHolding(h)}
                    className={cn(ACTION_PILL, "hover:bg-[#EEF2FF] hover:text-[#3730A3]")}
                  >
                    标签
                  </button>
                )}
                {h.portfolioId && (
                  <button
                    type="button"
                    disabled={togglingHiddenId === h.id}
                    onClick={() => void handleToggleHidden(h, true)}
                    className={cn(ACTION_PILL, "hover:bg-slate-100 hover:text-[#14161A]")}
                    title="隐藏此资产，不计入总资产与统计"
                  >
                    隐藏
                  </button>
                )}
                <span
                  className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700"
                  title="该账户由 API 自动同步管理，不支持手工修改"
                >
                  <Lock className="h-3 w-3" /> API 只读
                </span>
              </div>
            ) : (
              <div className="inline-flex items-center gap-0.5">
                {onSaveHoldingTags && h.portfolioId && (
                  <button
                    type="button"
                    onClick={() => setTaggingHolding(h)}
                    className={cn(ACTION_PILL, "hover:bg-[#EEF2FF] hover:text-[#3730A3]")}
                  >
                    标签
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => setBuyingHolding(h)}
                  className={cn(ACTION_PILL, "hover:bg-emerald-50 hover:text-emerald-700")}
                >
                  买入
                </button>
                <button
                  type="button"
                  onClick={() => setSellingHolding(h)}
                  className={cn(ACTION_PILL, "hover:bg-orange-50 hover:text-orange-700")}
                >
                  卖出
                </button>
                <button
                  type="button"
                  onClick={() => setDeletingHolding(h)}
                  className={ACTION_PILL_DANGER}
                >
                  删除
                </button>
              </div>
            )}
          </td>
        </tr>
        {isExpanded && h.lots && h.lots.length > 0 && (
          <tr className="bg-[#FAFBFD]">
            <td colSpan={selectedAccount ? 7 : 8} className="px-6 py-4">
              <div className="rounded-xl border border-[#E6E9EF] bg-white p-4 text-xs">
                <div className="mb-2 text-xs font-semibold text-[#5A6272]">交易记录</div>
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-[#EEF0F4] text-[11px] font-medium text-[#767E8F]">
                      <th className="pb-2 text-left">日期</th>
                      <th className="pb-2 text-right">类型</th>
                      <th className="pb-2 text-right">份额</th>
                      <th className="pb-2 text-right">成本价</th>
                      <th className="pb-2 text-right">成本</th>
                      <th className="pb-2 text-right">手续费</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F3F6]">
                    {h.lots.map((lot) => (
                      <tr key={lot.id}>
                        <td className="py-2 text-[#4B5262]">
                          {lot.date ? new Date(lot.date).toLocaleDateString() : "-"}
                        </td>
                        <td className="py-2 text-right">
                          <span className={lot.type === "sell" ? BADGE_SELL : BADGE_BUY}>
                            {lot.type === "sell" ? "卖出" : "买入"}
                          </span>
                        </td>
                        <td className="py-2 text-right font-mono text-[#4B5262]">
                          {formatShares(lot.shares)}
                        </td>
                        <td className="py-2 text-right font-mono text-[#4B5262]">
                          {lot.costPrice ? formatPrice(lot.costPrice, h.currency || "CNY") : "-"}
                        </td>
                        <td className="privacy-sensitive py-2 text-right font-mono text-[#14161A]">
                          {lot.cost ? formatCurrencyByCode(lot.cost, h.currency || "CNY") : "-"}
                        </td>
                        <td className="privacy-sensitive py-2 text-right font-mono text-[#767E8F]">
                          {lot.fee ? formatCurrencyByCode(lot.fee, h.currency || "CNY") : "-"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </td>
          </tr>
        )}
      </React.Fragment>
    )
  }

  const renderHoldingCard = (h: HoldingWithAccount) => {
    const def = ASSET_DEFINITIONS[h.assetId]
    const isExpanded = expandedId === h.id
    const currency = h.currency || "CNY"
    const value = toDecimal(h.value)
    const cost = toDecimal(h.cost)
    const profit = value.minus(cost)
    const returnRate = cost.gt(0) ? profit.div(cost) : new Decimal(0)
    const profitColor = profit.isZero()
      ? "text-[#767E8F]"
      : getProfitColor(profit.gt(0), colorScheme)
    const hasCost = Boolean(h.cost && !cost.isZero())
    const hasDividends = toDecimal(h.totalDividends || "0").gt(0)
    const hasActivity =
      (h.lots && h.lots.length > 0) || !value.isZero() || !cost.isZero() || hasDividends

    return (
      <div key={h.id} className="px-4 py-3.5">
        <div
          className="flex cursor-pointer items-start justify-between gap-3"
          onClick={() => setExpandedId(isExpanded ? null : h.id)}
        >
          <div className="flex min-w-0 items-start gap-2.5">
            {isExpanded ? (
              <ChevronDown className="mt-2.5 h-4 w-4 shrink-0 text-[#767E8F]" />
            ) : (
              <ChevronRight className="mt-2.5 h-4 w-4 shrink-0 text-[#BFC6D2]" />
            )}
            <AssetIcon assetId={h.assetId} />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="truncate font-mono text-sm font-medium text-[#14161A]">
                  {h.symbol || h.name || "手工资产"}
                </span>
                {h.lots && h.lots.length > 0 && (
                  <span className={cn(BADGE_NEUTRAL, "font-sans text-[10px]")}>
                    {h.lots.length} 笔
                  </span>
                )}
                <span className={BADGE_CURRENCY}>{currency}</span>
                {!selectedAccount && (
                  <span className={BADGE_NEUTRAL}>{h.accountName || "未分配"}</span>
                )}
              </div>
              <p className="mt-0.5 truncate text-[11px] text-[#767E8F]">
                {h.symbol ? h.name || def.name : def.name}
              </p>
              {h.tags && h.tags.length > 0 && (
                <div className="mt-1.5 flex flex-wrap gap-1" onClick={(e) => e.stopPropagation()}>
                  {h.tags.map((tg) => (
                    <TagBadge
                      key={tg.id}
                      tag={tg}
                      onClick={
                        tags.length > 0
                          ? () =>
                              setFilter((prev) => ({
                                ...prev,
                                tagId: prev.tagId === tg.id ? "all" : tg.id,
                              }))
                          : undefined
                      }
                    />
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="shrink-0 text-right font-mono">
            <p className="privacy-sensitive text-sm font-semibold text-[#14161A]">
              {formatCurrencyByCode(h.value, currency)}
            </p>
            <p className={cn("privacy-sensitive mt-0.5 text-xs font-medium", profitColor)}>
              {profit.gt(0) ? "+" : ""}
              {formatCurrencyByCode(profit.toString(), currency)}
            </p>
            {cost.gt(0) ? (
              <p className={cn("text-[11px]", profitColor)}>
                {profit.gt(0) ? "+" : ""}
                {formatPercent(returnRate.toNumber())}
              </p>
            ) : hasActivity ? (
              <p className="text-[11px] text-emerald-600">
                已回本
                {cost.isNegative() ? (
                  <span className="privacy-sensitive">
                    {" · 净回收 "}
                    {formatCurrencyByCode(cost.abs().toString(), currency)}
                  </span>
                ) : (
                  ""
                )}
              </p>
            ) : (
              <p className="text-[11px] text-[#9AA2B1]">-</p>
            )}
          </div>
        </div>

        <div className="mt-2.5 grid grid-cols-2 gap-2 rounded-xl bg-[#FAFBFD] px-3 py-2 text-xs">
          <div className="min-w-0">
            <p className="text-[11px] text-[#767E8F]">净值 & 份额</p>
            {toDecimal(h.shares).gt(0) ? (
              <p className="mt-0.5 truncate font-mono text-[#4B5262]">
                {formatPrice(toDecimal(h.value).div(h.shares).toString(), currency)}{" "}
                <span className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</span>
              </p>
            ) : (
              <p className="mt-0.5 text-[#9AA2B1]">-</p>
            )}
          </div>
          <div className="min-w-0 text-right">
            <p className="text-[11px] text-[#767E8F]">净投入</p>
            {hasCost || hasDividends ? (
              <div className="mt-0.5 font-mono text-[#4B5262]">
                <p className="privacy-sensitive truncate">
                  {hasCost ? formatCurrencyByCode(h.cost, currency) : "-"}
                </p>
                {hasDividends && (
                  <p className="truncate text-[11px] text-amber-700">
                    分红{" "}
                    <span className="privacy-sensitive">
                      {formatCurrencyByCode(h.totalDividends || "0", currency)}
                    </span>
                  </p>
                )}
              </div>
            ) : (
              <p className="mt-0.5 text-[#9AA2B1]">-</p>
            )}
          </div>
        </div>

        <div
          className="mt-2.5 flex flex-wrap items-center gap-1 border-t border-[#F1F3F6] pt-2.5"
          onClick={(e) => e.stopPropagation()}
        >
          {isHoldingAPIManaged(h) ? (
            <>
              {onSaveHoldingTags && h.portfolioId && (
                <button
                  type="button"
                  onClick={() => setTaggingHolding(h)}
                  className={cn(ACTION_PILL, "hover:bg-[#EEF2FF] hover:text-[#3730A3]")}
                >
                  标签
                </button>
              )}
              {h.portfolioId && (
                <button
                  type="button"
                  disabled={togglingHiddenId === h.id}
                  onClick={() => void handleToggleHidden(h, true)}
                  className={cn(ACTION_PILL, "hover:bg-slate-100 hover:text-[#14161A]")}
                  title="隐藏此资产，不计入总资产与统计"
                >
                  隐藏
                </button>
              )}
              <span
                className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700"
                title="该账户由 API 自动同步管理，不支持手工修改"
              >
                <Lock className="h-3 w-3" /> API 托管只读
              </span>
            </>
          ) : (
            <>
              {onSaveHoldingTags && h.portfolioId && (
                <button
                  type="button"
                  onClick={() => setTaggingHolding(h)}
                  className={cn(ACTION_PILL, "hover:bg-[#EEF2FF] hover:text-[#3730A3]")}
                >
                  标签
                </button>
              )}
              <button
                type="button"
                onClick={() => setBuyingHolding(h)}
                className={cn(ACTION_PILL, "hover:bg-emerald-50 hover:text-emerald-700")}
              >
                买入
              </button>
              <button
                type="button"
                onClick={() => setSellingHolding(h)}
                className={cn(ACTION_PILL, "hover:bg-orange-50 hover:text-orange-700")}
              >
                卖出
              </button>
              <button
                type="button"
                onClick={() => setDeletingHolding(h)}
                className={cn(ACTION_PILL_DANGER, "ml-auto")}
              >
                删除
              </button>
            </>
          )}
        </div>

        {isExpanded && h.lots && h.lots.length > 0 && (
          <div className="mt-3 rounded-xl border border-[#E6E9EF] bg-[#FAFBFD] p-3 text-xs">
            <div className="mb-2 text-xs font-semibold text-[#5A6272]">交易记录</div>
            <div className="space-y-2">
              {h.lots.map((lot) => (
                <div key={lot.id} className="rounded-lg border border-[#EEF0F4] bg-white px-3 py-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className="flex items-center gap-2">
                      <span className={lot.type === "sell" ? BADGE_SELL : BADGE_BUY}>
                        {lot.type === "sell" ? "卖出" : "买入"}
                      </span>
                      <span className="font-mono text-[#4B5262]">
                        {lot.date ? new Date(lot.date).toLocaleDateString() : "-"}
                      </span>
                    </span>
                    <span className="privacy-sensitive font-mono font-medium text-[#14161A]">
                      {lot.cost ? formatCurrencyByCode(lot.cost, currency) : "-"}
                    </span>
                  </div>
                  <div className="mt-1.5 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 font-mono text-[11px] text-[#5A6272]">
                    <span>
                      {formatShares(lot.shares)} 股 · 单价{" "}
                      {lot.costPrice ? formatPrice(lot.costPrice, currency) : "-"}
                    </span>
                    {lot.fee && toDecimal(lot.fee).gt(0) && (
                      <span>
                        手续费{" "}
                        <span className="privacy-sensitive">
                          {formatCurrencyByCode(lot.fee, currency)}
                        </span>
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    )
  }

  const colSpan = selectedAccount ? 7 : 8

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <h2 className="text-lg font-semibold tracking-tight text-[#14161A]">账户视图</h2>
          {selectedAccount && <span className={BADGE_NEUTRAL}>{selectedAccount.name}</span>}
          {isSelectedAccountAPI && (
            <span className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-0.5 text-xs font-medium text-indigo-700">
              <Cloud className="h-3 w-3" /> API 托管
            </span>
          )}
        </div>
        {!selectedAccount && hasAnyAPIAccount && (
          <div className="inline-flex rounded-lg border border-[#DCE0E8] bg-white p-0.5 text-xs">
            {(
              [
                ["all", "全部账户"],
                ["manual", "手工账户"],
                ["api", "API 账户"],
              ] as const
            ).map(([value, label]) => (
              <button
                key={value}
                type="button"
                onClick={() => setManagementFilter(value)}
                className={cn(
                  "rounded-md px-2.5 py-1 font-medium transition-colors",
                  managementFilter === value
                    ? "bg-[#14161A] text-white"
                    : "text-[#5A6272] hover:text-[#14161A]"
                )}
              >
                {label}
              </button>
            ))}
          </div>
        )}
      </div>

      <div className={cn(CARD_CLASS, "flex flex-col overflow-hidden")}>
        <div className={cn(CARD_HEADER_CLASS, "flex-wrap")}>
          <div className="flex items-center gap-2.5">
            <h3 className={SECTION_TITLE_CLASS}>持仓明细</h3>
            {visibleHoldings.length > 0 && (
              <span className={BADGE_NEUTRAL}>
                {isFiltered || managementFilter !== "all"
                  ? `${filteredHoldings.length}/${visibleHoldings.length} 项`
                  : `${visibleHoldings.length} 项`}
              </span>
            )}
            {hiddenHoldings.length > 0 && (
              <button
                type="button"
                onClick={() => setShowHidden((prev) => !prev)}
                className={cn(
                  "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-medium transition-colors",
                  showHidden
                    ? "border-slate-300 bg-slate-100 text-[#14161A]"
                    : "border-[#E6E9EF] bg-white text-[#5A6272] hover:bg-[#F5F7FA] hover:text-[#14161A]"
                )}
              >
                <EyeOff className="h-3 w-3" />
                {showHidden
                  ? `收起已隐藏 (${hiddenHoldings.length})`
                  : `已隐藏 ${hiddenHoldings.length} 项`}
              </button>
            )}
          </div>
          {isSelectedAccountAPI ? (
            <span
              className="inline-flex items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-700"
              title="API 托管账户的持仓由平台自动同步，不支持手工录入"
            >
              <Lock className="h-3.5 w-3.5" />
              API 自动同步（只读）
            </span>
          ) : (
            <button
              type="button"
              onClick={() => setIsAdding(true)}
              className={cn(BTN_PRIMARY, "h-9 px-3.5 text-xs sm:h-8")}
            >
              <Plus className="h-3.5 w-3.5" />
              录入资产
            </button>
          )}
        </div>

        {showHidden && hiddenHoldings.length > 0 && (
          <div className="border-b border-[#EEF0F4] bg-[#FAFBFD] px-4 py-3 sm:px-6">
            <div className="mb-2 flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 text-xs font-medium text-[#5A6272]">
                <EyeOff className="h-3.5 w-3.5 text-[#767E8F]" />
                <span>已隐藏资产（{hiddenHoldings.length} 项）</span>
                <span className="font-normal text-[#9AA2B1]">· 不计入总资产、收益、快照与通知</span>
              </div>
            </div>
            <div className="divide-y divide-[#EEF0F4] rounded-xl border border-[#E6E9EF] bg-white">
              {hiddenHoldings.map((h) => (
                <div
                  key={h.id}
                  className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 text-xs"
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <AssetIcon assetId={h.assetId} />
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate font-mono font-medium text-[#374151]">
                          {h.symbol || h.name || "未命名资产"}
                        </span>
                        <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
                        {!selectedAccount && h.accountName && (
                          <span className={BADGE_NEUTRAL}>{h.accountName}</span>
                        )}
                      </div>
                      {h.symbol && h.name && h.name !== h.symbol && (
                        <p className="truncate text-[11px] text-[#767E8F]">{h.name}</p>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-3">
                    <div className="text-right font-mono text-[#5A6272]">
                      <p className="privacy-sensitive font-medium">
                        {formatCurrencyByCode(h.value, h.currency || "CNY")}
                      </p>
                      {toDecimal(h.shares).gt(0) && (
                        <p className="text-[11px] text-[#9AA2B1]">× {formatShares(h.shares)}</p>
                      )}
                    </div>
                    <button
                      type="button"
                      disabled={togglingHiddenId === h.id}
                      onClick={() => void handleToggleHidden(h, false)}
                      className={cn(
                        ACTION_PILL,
                        "inline-flex items-center gap-1 border border-[#DCE0E8] bg-white text-[#14161A] hover:bg-indigo-50 hover:text-indigo-700"
                      )}
                    >
                      <Eye className="h-3 w-3" />
                      恢复显示
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {visibleHoldings.length > 0 && (
          <HoldingsToolbar
            filter={effectiveFilter}
            onChange={handleFilterChange}
            onReset={handleResetFilter}
            totalCount={visibleHoldings.length}
            filteredCount={filteredHoldings.length}
            currencies={filterOptions.currencies}
            accountOptions={filterOptions.accountOptions}
            assetCounts={filterOptions.assetCounts}
            tags={tags}
            tagCounts={filterOptions.tagCounts}
            untaggedCount={filterOptions.untaggedCount}
            showAccountFilter={false}
            displayCurrency={displayCurrency}
            filteredSummary={{
              totalDisplay: filteredSummary.totalDisplay.toString(),
              allRatesAvailable: filteredSummary.allRatesAvailable,
            }}
          />
        )}

        {holdings === null ? (
          <div className="flex flex-col items-center justify-center gap-2.5 p-12 text-[#767E8F]">
            <LoaderCircle className="h-5 w-5 animate-spin" />
            <p className="text-sm">正在加载持仓...</p>
          </div>
        ) : isDesktop ? (
          <div className="grow overflow-x-auto">
            <table className="w-full text-left">
              <thead className={TABLE_HEAD_CLASS}>
                <tr>
                  <th className="px-6 py-3">资产大类</th>
                  <th className="px-6 py-3">代码/名称</th>
                  {!selectedAccount && <th className="px-6 py-3">账户</th>}
                  <th className="px-6 py-3 text-right">净值 & 份额</th>
                  <th className="px-6 py-3 text-right">净投入</th>
                  <th className="px-6 py-3 text-right">盈亏</th>
                  <th className="px-6 py-3 text-right">当前总市值</th>
                  <th className="px-6 py-3 text-right">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F3F6] bg-white text-[#14161A]">
                {visibleHoldings.length === 0 ? (
                  <tr>
                    <td colSpan={colSpan} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                      {hiddenHoldings.length > 0
                        ? `当前所有持仓已隐藏（共 ${hiddenHoldings.length} 项），可点击上方“已隐藏”按钮恢复显示`
                        : "暂无持仓数据，点击“录入资产”开始"}
                    </td>
                  </tr>
                ) : filteredHoldings.length === 0 ? (
                  <tr>
                    <td colSpan={colSpan} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                      <p>没有符合筛选条件的持仓</p>
                      <button
                        type="button"
                        onClick={handleResetFilter}
                        className={cn(BTN_SECONDARY, "mt-3 h-8 px-3 text-xs")}
                      >
                        重置筛选
                      </button>
                    </td>
                  </tr>
                ) : showGrouped ? (
                  accountGroups.map((group) => (
                    <React.Fragment key={group.key}>
                      <tr>
                        <td
                          colSpan={colSpan}
                          className="border-y border-[#EEF0F4] bg-[#FAFBFD] px-6 py-2.5"
                        >
                          <div className="flex items-center justify-between">
                            <span className="text-xs font-semibold text-[#14161A]">
                              {group.accountName}
                            </span>
                            <span className={BADGE_NEUTRAL}>{group.holdings.length} 个持仓</span>
                          </div>
                        </td>
                      </tr>
                      {group.holdings.map((h) => renderHoldingRow(h))}
                    </React.Fragment>
                  ))
                ) : (
                  filteredHoldings.map((h) => renderHoldingRow(h))
                )}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="divide-y divide-[#EEF0F4] bg-white">
            {visibleHoldings.length === 0 ? (
              <div className="px-4 py-12 text-center text-sm text-[#9AA2B1]">
                {hiddenHoldings.length > 0
                  ? `当前所有持仓已隐藏（共 ${hiddenHoldings.length} 项），可点击上方“已隐藏”按钮恢复显示`
                  : "暂无持仓数据，点击“录入资产”开始"}
              </div>
            ) : filteredHoldings.length === 0 ? (
              <div className="px-4 py-12 text-center text-sm text-[#9AA2B1]">
                <p>没有符合筛选条件的持仓</p>
                <button
                  type="button"
                  onClick={handleResetFilter}
                  className={cn(BTN_SECONDARY, "mt-3 h-8 px-3 text-xs")}
                >
                  重置筛选
                </button>
              </div>
            ) : showGrouped ? (
              accountGroups.map((group) => (
                <div key={group.key}>
                  <div className="flex items-center justify-between border-y border-[#EEF0F4] bg-[#FAFBFD] px-4 py-2.5">
                    <span className="text-xs font-semibold text-[#14161A]">
                      {group.accountName}
                    </span>
                    <span className={BADGE_NEUTRAL}>{group.holdings.length} 个持仓</span>
                  </div>
                  <div className="divide-y divide-[#EEF0F4]">
                    {group.holdings.map((h) => renderHoldingCard(h))}
                  </div>
                </div>
              ))
            ) : (
              filteredHoldings.map((h) => renderHoldingCard(h))
            )}
          </div>
        )}
      </div>

      {buyingHolding && currentPortfolio && buyingHolding.portfolioId && (
        <BuyModal
          portfolioId={buyingHolding.portfolioId}
          holding={buyingHolding}
          onConfirm={handleBuyConfirm}
          onClose={() => setBuyingHolding(null)}
          accounts={accounts}
          accountId={selectedAccount?.id}
        />
      )}
      {sellingHolding && currentPortfolio && sellingHolding.portfolioId && (
        <SellModal
          portfolioId={sellingHolding.portfolioId}
          holding={sellingHolding}
          displayCurrency={sellingHolding.currency || "CNY"}
          onConfirm={handleSellConfirm}
          onClose={() => setSellingHolding(null)}
          accounts={accounts}
        />
      )}
      {deletingHolding && deletingHolding.portfolioId && (
        <ConfirmDialog
          title="删除资产"
          message={`确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}？此操作不可撤销。`}
          onConfirm={async () => {
            try {
              await api.deleteHolding(deletingHolding.portfolioId!, deletingHolding.id)
              await loadHoldings()
              await onRefreshAvailableFunds()
              await onHoldingsChange?.()
            } catch (e) {
              console.error("Failed to delete holding", e)
              showToast(e instanceof Error ? e.message : "删除资产失败", "error")
            }
            setDeletingHolding(null)
          }}
          onCancel={() => setDeletingHolding(null)}
        />
      )}
      {taggingHolding && onSaveHoldingTags && taggingHolding.portfolioId && (
        <HoldingTagModal
          holding={taggingHolding}
          allTags={tags}
          onSave={async (tagIds) => {
            await onSaveHoldingTags(taggingHolding.portfolioId!, taggingHolding.id, tagIds)
            await loadHoldings()
          }}
          onQuickCreateTag={onQuickCreateTag}
          onClose={() => setTaggingHolding(null)}
        />
      )}
      {isAdding && currentPortfolio && (
        <AddHoldingForm
          onAddHolding={handleAddHolding}
          onClose={() => setIsAdding(false)}
          accounts={accounts}
          accountId={selectedAccount?.id}
          tags={tags}
        />
      )}
    </div>
  )
}
