import React, { useState, useCallback, useEffect, useMemo } from "react"
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  BookmarkPlus,
  ChevronDown,
  ChevronRight,
  Lock,
  Plus,
  RefreshCw,
  X,
} from "lucide-react"
import {
  Account,
  AssetId,
  ASSET_DEFINITIONS,
  Dividend,
  Holding,
  HoldingLot,
  MergedHolding,
  Portfolio,
  ColorScheme,
} from "../types"
import AssetIcon from "./AssetIcon"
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
import AddHoldingForm from "./AddHoldingForm"
import BuyModal from "./BuyModal"
import SellModal from "./SellModal"
import DividendModal from "./DividendModal"
import ConfirmDialog from "./ConfirmDialog"
import { useToast } from "./toast-context"
import { useMediaQuery } from "../hooks/useMediaQuery"
import HoldingExpandedDetail, {
  HoldingExpandedDetailContent,
} from "./holdings/HoldingExpandedDetail"
import HoldingsToolbar from "./holdings/HoldingsToolbar"
import {
  DEFAULT_HOLDINGS_FILTER,
  HoldingsFilterState,
  HoldingsSortField,
  computeHoldingMetrics,
  extractHoldingsFilterOptions,
  filterAndSortHoldings,
  hasActiveHoldingsFilter,
  summarizeHoldings,
} from "./holdings/query"
import { LotGroup, getHoldingIds, parseNonNegativeDecimal } from "./holdings/utils"
import {
  ACTION_PILL,
  ACTION_PILL_DANGER,
  BADGE_CURRENCY,
  BADGE_NEUTRAL,
  BTN_GHOST,
  BTN_PRIMARY,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  INPUT_COMPACT_CLASS,
  SECTION_TITLE_CLASS,
  TABLE_HEAD_CLASS,
  TABLE_ROW_CLASS,
} from "./ui/styles"

interface HoldingsManagerProps {
  portfolioId: string
  holdings: MergedHolding[]
  setHoldings: React.Dispatch<React.SetStateAction<MergedHolding[]>>
  total: string
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onUpdateHolding: (id: string, updates: Partial<Holding>) => void | Promise<void>
  onRemoveHolding: (id: string) => void | Promise<void>
  onSaveRecord: () => void | Promise<void>
  colorScheme: ColorScheme
  displayCurrency: string
  onRefreshAvailableFunds: () => Promise<void>
  onSyncComplete: (status: { lastSyncAt: string; lastSyncErr?: string; syncing: boolean }) => void
  accounts?: Account[]
  portfolios?: Portfolio[]
  exchangeRates?: Record<string, string>
  assetFilter?: AssetId | "all"
  onAssetFilterChange?: (next: AssetId | "all") => void
}

export default function HoldingsManager({
  portfolioId,
  holdings,
  setHoldings,
  total,
  onAddHolding,
  onUpdateHolding,
  onRemoveHolding,
  onSaveRecord,
  colorScheme,
  displayCurrency,
  onRefreshAvailableFunds,
  onSyncComplete,
  accounts = [],
  portfolios = [],
  exchangeRates = {},
  assetFilter,
  onAssetFilterChange,
}: HoldingsManagerProps) {
  const { showToast } = useToast()
  const isDesktop = useMediaQuery("(min-width: 768px)")
  const [filter, setFilter] = useState<HoldingsFilterState>(DEFAULT_HOLDINGS_FILTER)
  const [isAdding, setIsAdding] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [expandedId, setExpandedId] = useState<string | null>(null)
  const [collapsedAccounts, setCollapsedAccounts] = useState<Set<string>>(new Set())
  const [editingValueId, setEditingValueId] = useState<string | null>(null)
  const [editingValueHoldingId, setEditingValueHoldingId] = useState<string | null>(null)
  const [tempEditValue, setTempEditValue] = useState("")
  const [editingLotId, setEditingLotId] = useState<string | null>(null)
  const [sellingHolding, setSellingHolding] = useState<MergedHolding | null>(null)
  const [buyingHolding, setBuyingHolding] = useState<MergedHolding | null>(null)
  const [deletingHolding, setDeletingHolding] = useState<MergedHolding | null>(null)
  const [dividendHolding, setDividendHolding] = useState<MergedHolding | null>(null)
  const [expandedDividends, setExpandedDividends] = useState<Dividend[]>([])
  const [editingDividend, setEditingDividend] = useState<Dividend | null>(null)
  const [deletingDividend, setDeletingDividend] = useState<Dividend | null>(null)
  const [editingCostHolding, setEditingCostHolding] = useState<MergedHolding | null>(null)
  const [editingCostTargetId, setEditingCostTargetId] = useState<string>("")
  const [tempCostPrice, setTempCostPrice] = useState<string>("")
  const [savingCost, setSavingCost] = useState(false)
  const [movingHolding, setMovingHolding] = useState<MergedHolding | null>(null)
  const [movingTargetHoldingId, setMovingTargetHoldingId] = useState<string>("")
  const [movingAccountId, setMovingAccountId] = useState<string>("")
  const [movingPortfolioId, setMovingPortfolioId] = useState<string>("")
  const [savingMove, setSavingMove] = useState(false)
  const [deletingLot, setDeletingLot] = useState<{
    holdingId: string
    holding: Holding
    lotId: string
  } | null>(null)

  const expandedHolding = holdings.find((item) => item.id === expandedId)
  const expandedHoldingIdsKey = expandedHolding ? getHoldingIds(expandedHolding).join(",") : ""
  const apiAccountIds = useMemo(
    () => new Set(accounts.filter((a) => a.managementType === "api").map((a) => a.id)),
    [accounts]
  )
  const manualAccounts = useMemo(
    () => accounts.filter((a) => a.managementType !== "api"),
    [accounts]
  )
  const canMoveHoldings = manualAccounts.length > 1 || portfolios.length > 1
  const isHoldingAllAPIManaged = useCallback(
    (h: MergedHolding) => {
      if (h.accounts && h.accounts.length > 0) {
        return h.accounts.every((a) => apiAccountIds.has(a.accountId))
      }
      return apiAccountIds.has(h.accountId)
    },
    [apiAccountIds]
  )

  const openMoveModal = useCallback(
    (h: MergedHolding) => {
      const subs = h.accounts || []
      const target = subs[0]
      setMovingHolding(h)
      setMovingTargetHoldingId(target?.holdingId || h.id)
      setMovingAccountId(target?.accountId || h.accountId)
      setMovingPortfolioId(portfolioId)
    },
    [portfolioId]
  )

  const handleSaveMove = useCallback(async () => {
    if (!movingHolding || !movingTargetHoldingId) return
    const subs = movingHolding.accounts || []
    const currentSub = subs.find((a) => a.holdingId === movingTargetHoldingId)
    const currentAccountId = currentSub?.accountId || movingHolding.accountId
    const isSelectedAPI = apiAccountIds.has(currentAccountId)

    const updates: Partial<Holding> = {}
    if (!isSelectedAPI && movingAccountId && movingAccountId !== currentAccountId) {
      updates.accountId = movingAccountId
    }
    if (movingPortfolioId && movingPortfolioId !== portfolioId) {
      updates.portfolioId = movingPortfolioId
    }
    if (!updates.accountId && !updates.portfolioId) {
      setMovingHolding(null)
      return
    }

    setSavingMove(true)
    try {
      await onUpdateHolding(movingTargetHoldingId, updates)
      if (updates.portfolioId && expandedId === movingHolding.id) {
        setExpandedId(null)
      }
      showToast(
        updates.portfolioId && updates.accountId
          ? "已迁移持仓至目标组合与账户"
          : updates.portfolioId
            ? "已迁移持仓至目标组合"
            : "已更新持仓所属账户",
        "success"
      )
      setMovingHolding(null)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "调整持仓归属失败", "error")
    } finally {
      setSavingMove(false)
    }
  }, [
    apiAccountIds,
    expandedId,
    movingAccountId,
    movingHolding,
    movingPortfolioId,
    movingTargetHoldingId,
    onUpdateHolding,
    portfolioId,
    showToast,
  ])

  const openEditCostModal = useCallback(
    (h: MergedHolding) => {
      const apiSubs = (h.accounts || []).filter((a) => apiAccountIds.has(a.accountId))
      const targetId = apiSubs[0]?.holdingId || h.accounts?.[0]?.holdingId || h.id
      setEditingCostHolding(h)
      setEditingCostTargetId(targetId)
      setTempCostPrice(String(h.costPrice || ""))
    },
    [apiAccountIds]
  )

  const handleSaveCostOverride = useCallback(async () => {
    if (!editingCostHolding || !editingCostTargetId) return
    const trimmed = tempCostPrice.trim()
    const parsed = Number(trimmed)
    if (trimmed === "" || Number.isNaN(parsed) || parsed < 0) {
      showToast("请输入有效的非负成本价", "error")
      return
    }
    setSavingCost(true)
    try {
      await api.updateHolding(portfolioId, editingCostTargetId, { costPrice: trimmed })
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
      showToast("已更新 API 持仓成本价（后续同步将保留该成本）", "success")
      setEditingCostHolding(null)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "更新成本价失败", "error")
    } finally {
      setSavingCost(false)
    }
  }, [editingCostHolding, editingCostTargetId, portfolioId, setHoldings, showToast, tempCostPrice])

  const fetchMergedDividends = useCallback(async (pid: string, ids: string[]) => {
    const lists = await Promise.all(ids.map((hid) => api.fetchDividends(pid, hid)))
    return lists
      .flat()
      .sort((a, b) => new Date(b.paymentDate).getTime() - new Date(a.paymentDate).getTime())
  }, [])

  useEffect(() => {
    if (!expandedId || !expandedHoldingIdsKey) return
    let cancelled = false
    const ids = expandedHoldingIdsKey.split(",")
    fetchMergedDividends(portfolioId, ids)
      .then((data) => {
        if (!cancelled) setExpandedDividends(data)
      })
      .catch(() => {
        if (!cancelled) setExpandedDividends([])
      })
    return () => {
      cancelled = true
    }
  }, [expandedId, expandedHoldingIdsKey, portfolioId, fetchMergedDividends])

  const syncAllPrices = useCallback(async () => {
    setSyncing(true)
    try {
      const status = await api.triggerSync(portfolioId)
      onSyncComplete(status)
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "同步价格失败", "error")
    } finally {
      setSyncing(false)
    }
  }, [onSyncComplete, setHoldings, portfolioId, showToast])

  const saveEditLot = useCallback(
    async (
      targetHoldingId: string,
      _h: Holding,
      lotId: string,
      updatedFields: Partial<HoldingLot>
    ): Promise<boolean> => {
      try {
        await api.updateLot(portfolioId, targetHoldingId, lotId, updatedFields)
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
        await onRefreshAvailableFunds()
        setEditingLotId(null)
        return true
      } catch (e) {
        showToast(e instanceof Error ? e.message : "更新交易记录失败", "error")
        return false
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const deleteEditLot = useCallback(
    async (targetHoldingId: string, _h: Holding, lotId: string) => {
      try {
        await api.deleteLot(portfolioId, targetHoldingId, lotId)
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
        setEditingLotId(null)
        await onRefreshAvailableFunds()
      } catch (e) {
        showToast(e instanceof Error ? e.message : "删除交易记录失败", "error")
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const handleSellConfirm = useCallback(async () => {
    try {
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
    }
    await onRefreshAvailableFunds()
  }, [portfolioId, setHoldings, onRefreshAvailableFunds, showToast])

  const handleBuyConfirm = useCallback(async () => {
    try {
      const freshHoldings = await api.fetchHoldings(portfolioId)
      setHoldings(freshHoldings)
    } catch (e) {
      showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
    }
    await onRefreshAvailableFunds()
  }, [portfolioId, setHoldings, onRefreshAvailableFunds, showToast])

  const handleDividendConfirm = useCallback(
    async (savedDividend: Dividend) => {
      if (expandedHoldingIdsKey.split(",").includes(savedDividend.holdingId)) {
        setExpandedDividends((current) =>
          [savedDividend, ...current.filter((item) => item.id !== savedDividend.id)].sort(
            (a, b) => new Date(b.paymentDate).getTime() - new Date(a.paymentDate).getTime()
          )
        )
      }
      try {
        const freshHoldings = await api.fetchHoldings(portfolioId)
        setHoldings(freshHoldings)
      } catch (e) {
        showToast(e instanceof Error ? e.message : "刷新持仓失败", "error")
      }
      await onRefreshAvailableFunds()
    },
    [expandedHoldingIdsKey, portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const handleToggleAccount = useCallback((groupKey: string) => {
    setCollapsedAccounts((prev) => {
      const next = new Set(prev)
      if (next.has(groupKey)) next.delete(groupKey)
      else next.add(groupKey)
      return next
    })
  }, [])

  const handleRequestDeleteLot = useCallback(
    (holdingId: string, holding: Holding, lotId: string) => {
      setDeletingLot({ holdingId, holding, lotId })
    },
    []
  )

  const handleCancelEditLot = useCallback(() => {
    setEditingLotId(null)
  }, [])

  const filterOptions = useMemo(
    () => extractHoldingsFilterOptions(holdings, accounts),
    [holdings, accounts]
  )
  const effectiveFilter = useMemo<HoldingsFilterState>(
    () => ({
      ...filter,
      assetId: assetFilter ?? filter.assetId,
      currency: filterOptions.currencies.includes(filter.currency) ? filter.currency : "all",
      accountId: filterOptions.accountOptions.some((a) => a.id === filter.accountId)
        ? filter.accountId
        : "all",
    }),
    [filter, assetFilter, filterOptions.currencies, filterOptions.accountOptions]
  )
  const filteredHoldings = useMemo(
    () => filterAndSortHoldings(holdings, effectiveFilter, displayCurrency, exchangeRates),
    [holdings, effectiveFilter, displayCurrency, exchangeRates]
  )
  const filteredSummary = useMemo(
    () => summarizeHoldings(filteredHoldings, displayCurrency, exchangeRates),
    [filteredHoldings, displayCurrency, exchangeRates]
  )
  const isFiltered = hasActiveHoldingsFilter(effectiveFilter)
  const portfolioTotalD = useMemo(() => toDecimal(total), [total])

  const handleFilterChange = useCallback(
    (patch: Partial<HoldingsFilterState>) => {
      if (patch.assetId !== undefined && onAssetFilterChange) {
        onAssetFilterChange(patch.assetId)
      }
      setFilter((prev) => ({ ...prev, ...patch }))
    },
    [onAssetFilterChange]
  )

  const handleResetFilter = useCallback(() => {
    if (onAssetFilterChange) {
      onAssetFilterChange("all")
    }
    setFilter(DEFAULT_HOLDINGS_FILTER)
  }, [onAssetFilterChange])

  const handleHeaderSort = useCallback((field: HoldingsSortField) => {
    setFilter((prev) => {
      if (prev.sortBy !== field) {
        return {
          ...prev,
          sortBy: field,
          sortDir: field === "name" || field === "assetId" ? "asc" : "desc",
        }
      }
      if (prev.sortDir === "desc") {
        return { ...prev, sortDir: "asc" }
      }
      return { ...prev, sortBy: "default", sortDir: "desc" }
    })
  }, [])

  const renderSortHeader = (field: HoldingsSortField, label: string, alignRight = false) => {
    const active = effectiveFilter.sortBy === field
    const ariaSort: "ascending" | "descending" | "none" = active
      ? effectiveFilter.sortDir === "asc"
        ? "ascending"
        : "descending"
      : "none"
    return (
      <th className={cn("px-6 py-3", alignRight && "text-right")} aria-sort={ariaSort}>
        <button
          type="button"
          onClick={() => handleHeaderSort(field)}
          className={cn(
            "inline-flex items-center gap-1 whitespace-nowrap font-semibold transition-colors hover:text-[#14161A]",
            alignRight && "flex-row-reverse",
            active && "text-[#14161A]"
          )}
        >
          <span>{label}</span>
          {active ? (
            effectiveFilter.sortDir === "asc" ? (
              <ArrowUp className="h-3 w-3 shrink-0" aria-hidden="true" />
            ) : (
              <ArrowDown className="h-3 w-3 shrink-0" aria-hidden="true" />
            )
          ) : (
            <ArrowUpDown className="h-3 w-3 shrink-0 opacity-35" aria-hidden="true" />
          )}
        </button>
      </th>
    )
  }

  // Pre-compute lot groups for each holding (for merged view)
  const lotGroupsByHolding = new Map<string, LotGroup[]>()
  for (const h of holdings) {
    const accs = ("accounts" in h ? h.accounts : null) || []
    if (accs.length > 1) {
      lotGroupsByHolding.set(
        h.id,
        accs.map((acc) => ({
          name: acc.accountName || "未分配",
          lots: acc.lots || [],
          holdingId: acc.holdingId,
        }))
      )
    } else {
      lotGroupsByHolding.set(h.id, [
        { name: accs[0]?.accountName || "未分配", lots: h.lots || [], holdingId: h.id },
      ])
    }
  }

  const renderValuationEditor = (h: MergedHolding, fullWidth = false) => (
    <div
      className={cn("flex items-center gap-1.5 font-sans", fullWidth ? "flex-wrap" : "justify-end")}
      onClick={(e) => e.stopPropagation()}
    >
      {h.accounts && h.accounts.length > 1 && (
        <select
          value={editingValueHoldingId || h.accounts[0].holdingId}
          onChange={(e) => {
            const nextHid = e.target.value
            setEditingValueHoldingId(nextHid)
            const acc = h.accounts.find((a) => a.holdingId === nextHid)
            if (acc) setTempEditValue(acc.value.toString())
          }}
          className={cn(INPUT_COMPACT_CLASS, fullWidth ? "h-9 min-w-28 text-xs" : "h-8 text-xs")}
        >
          {h.accounts.map((acc) => (
            <option key={acc.holdingId} value={acc.holdingId}>
              {acc.accountName || "未分配"}
            </option>
          ))}
        </select>
      )}
      <input
        type="number"
        inputMode="decimal"
        value={tempEditValue}
        onChange={(e) => setTempEditValue(e.target.value)}
        className={cn(
          INPUT_COMPACT_CLASS,
          fullWidth
            ? "h-9 min-w-24 flex-1 text-right font-mono"
            : "h-8 w-24 text-right font-mono text-xs"
        )}
        autoFocus
      />
      <button
        type="button"
        onClick={async () => {
          const val = parseNonNegativeDecimal(tempEditValue)
          if (!val) {
            showToast("请输入有效的非负估值", "error")
            return
          }
          try {
            await onUpdateHolding(editingValueHoldingId || h.id, {
              value: val.toString(),
            })
            setEditingValueId(null)
            setEditingValueHoldingId(null)
          } catch (e) {
            showToast(e instanceof Error ? e.message : "更新估值失败", "error")
          }
        }}
        className={cn(
          BTN_PRIMARY,
          fullWidth ? "h-9 rounded-lg px-3 text-xs" : "h-8 rounded-lg px-2.5 text-xs"
        )}
      >
        保存
      </button>
      <button
        type="button"
        onClick={() => {
          setEditingValueId(null)
          setEditingValueHoldingId(null)
        }}
        className={cn(
          BTN_GHOST,
          fullWidth ? "h-9 rounded-lg px-2.5 text-xs" : "h-8 rounded-lg px-2 text-xs"
        )}
      >
        取消
      </button>
    </div>
  )

  return (
    <div className={cn(CARD_CLASS, "flex flex-col overflow-hidden")}>
      <div className={cn(CARD_HEADER_CLASS, "flex-wrap")}>
        <div className="flex items-center gap-2.5">
          <h3 className={SECTION_TITLE_CLASS}>资产明细</h3>
          {holdings.length > 0 && (
            <span className={BADGE_NEUTRAL}>
              {isFiltered
                ? `${filteredHoldings.length}/${holdings.length} 项`
                : `${holdings.length} 项`}
            </span>
          )}
        </div>
        <div className="flex w-full flex-wrap gap-2 sm:w-auto">
          <button
            type="button"
            onClick={syncAllPrices}
            disabled={syncing}
            className={cn(
              BTN_SECONDARY,
              "h-9 flex-1 whitespace-nowrap px-2.5 text-xs sm:h-8 sm:flex-none sm:px-3"
            )}
          >
            <RefreshCw className={cn("h-3.5 w-3.5", syncing && "animate-spin")} />
            {syncing ? "同步中..." : "同步价格"}
          </button>
          <button
            type="button"
            onClick={async () => {
              try {
                await onSaveRecord()
              } catch (e) {
                showToast(e instanceof Error ? e.message : "保存记录失败", "error")
              }
            }}
            className={cn(
              BTN_SECONDARY,
              "h-9 flex-1 whitespace-nowrap px-2.5 text-xs sm:h-8 sm:flex-none sm:px-3"
            )}
          >
            <BookmarkPlus className="h-3.5 w-3.5" />
            保存记录
          </button>
          <button
            type="button"
            onClick={() => setIsAdding(!isAdding)}
            className={cn(
              isAdding ? BTN_SECONDARY : BTN_PRIMARY,
              "h-9 flex-1 whitespace-nowrap px-3 text-xs sm:h-8 sm:flex-none sm:px-3.5"
            )}
          >
            {isAdding ? <X className="h-3.5 w-3.5" /> : <Plus className="h-3.5 w-3.5" />}
            {isAdding ? "取消" : "录入资产"}
          </button>
        </div>
      </div>

      {isAdding && (
        <AddHoldingForm
          onAddHolding={onAddHolding}
          onClose={() => setIsAdding(false)}
          accounts={accounts}
        />
      )}

      {holdings.length > 0 && (
        <HoldingsToolbar
          filter={effectiveFilter}
          onChange={handleFilterChange}
          onReset={handleResetFilter}
          totalCount={holdings.length}
          filteredCount={filteredHoldings.length}
          currencies={filterOptions.currencies}
          accountOptions={filterOptions.accountOptions}
          assetCounts={filterOptions.assetCounts}
          showAccountFilter={true}
          displayCurrency={displayCurrency}
          filteredSummary={{
            totalDisplay: filteredSummary.totalDisplay.toString(),
            allRatesAvailable: filteredSummary.allRatesAvailable,
          }}
        />
      )}

      {isDesktop ? (
        <div className="grow overflow-x-auto">
          <table className="w-full text-left">
            <thead className={TABLE_HEAD_CLASS}>
              <tr>
                {renderSortHeader("assetId", "资产大类")}
                {renderSortHeader("name", "代码/名称")}
                <th className="px-6 py-3 text-right">净值 & 份额</th>
                {renderSortHeader("cost", "净投入", true)}
                {renderSortHeader("profit", "盈亏", true)}
                {renderSortHeader("value", "当前总市值", true)}
                <th className="px-6 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F3F6] bg-white text-[#14161A]">
              {holdings.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
                    暂无资产明细，请在上方点击“录入资产”开始构建组合。
                  </td>
                </tr>
              ) : filteredHoldings.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-6 py-14 text-center text-sm text-[#9AA2B1]">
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
              ) : (
                filteredHoldings.map((h) => {
                  const def = ASSET_DEFINITIONS[h.assetId]
                  const isExpanded = expandedId === h.id
                  const holdingMetrics = computeHoldingMetrics(h, displayCurrency, exchangeRates)
                  const weightPct =
                    portfolioTotalD.gt(0) &&
                    holdingMetrics.hasDisplayRate &&
                    holdingMetrics.valueDisplay.gt(0)
                      ? holdingMetrics.valueDisplay.div(portfolioTotalD).times(100).toNumber()
                      : null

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
                            <p className="whitespace-nowrap text-sm font-medium text-[#14161A]">
                              {def.name}
                            </p>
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
                                <p
                                  className="max-w-37.5 truncate text-[11px] text-[#767E8F]"
                                  title={h.name}
                                >
                                  {h.name}
                                </p>
                                <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
                              </div>
                            </div>
                          ) : (
                            <div className="flex items-center gap-2">
                              <p className="text-sm font-medium text-[#14161A]">
                                {h.name || "手工资产"}
                              </p>
                              {h.lots && h.lots.length > 0 && (
                                <span className={cn(BADGE_NEUTRAL, "text-[10px]")}>
                                  {h.lots.length} 笔
                                </span>
                              )}
                              <span className={BADGE_CURRENCY}>{h.currency || "CNY"}</span>
                            </div>
                          )}
                        </td>
                        <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                          {h.symbol ? (
                            <div>
                              <p>{formatPrice(h.price, h.currency || "CNY")}</p>
                              <p className="text-[11px] text-[#9AA2B1]">
                                × {formatShares(h.shares)}
                              </p>
                            </div>
                          ) : toDecimal(h.shares).isPositive() ? (
                            <div>
                              <p>
                                {formatPrice(
                                  toDecimal(h.value).div(h.shares).toString(),
                                  h.currency || "CNY"
                                )}
                              </p>
                              <p className="text-[11px] text-[#9AA2B1]">
                                × {formatShares(h.shares)}
                              </p>
                            </div>
                          ) : (
                            <span className="text-xs text-[#9AA2B1]">-</span>
                          )}
                        </td>
                        <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                          {(() => {
                            const hasCost = Boolean(h.cost && !toDecimal(h.cost).isZero())
                            const hasDividends = toDecimal(h.totalDividends || "0").isPositive()
                            if (!hasCost && !hasDividends) {
                              return <span className="text-xs text-[#9AA2B1]">-</span>
                            }
                            return (
                              <div>
                                <p className="privacy-sensitive">
                                  {hasCost
                                    ? formatCurrencyByCode(h.cost, h.currency || "CNY")
                                    : "-"}
                                </p>
                                {hasDividends && (
                                  <p className="text-[11px] text-amber-700">
                                    累计分红{" "}
                                    <span className="privacy-sensitive">
                                      {formatCurrencyByCode(
                                        h.totalDividends || "0",
                                        h.currency || "CNY"
                                      )}
                                    </span>
                                  </p>
                                )}
                              </div>
                            )
                          })()}
                        </td>
                        <td className="px-6 py-4 text-right font-mono text-sm text-[#4B5262]">
                          {(() => {
                            const value = toDecimal(h.value)
                            const cost = toDecimal(h.cost)
                            if (
                              !Number.isFinite(value.toNumber()) ||
                              !Number.isFinite(cost.toNumber())
                            ) {
                              return <span className="text-xs text-[#9AA2B1]">-</span>
                            }
                            const profit = value.minus(cost)
                            const isPositive = profit.isPositive()
                            const profitColor = profit.isZero()
                              ? "text-[#767E8F]"
                              : getProfitColor(isPositive, colorScheme)
                            const hasActivity =
                              (h.lots && h.lots.length > 0) ||
                              !value.isZero() ||
                              !cost.isZero() ||
                              toDecimal(h.totalDividends || "0").isPositive()
                            return (
                              <div>
                                <p className={cn("privacy-sensitive font-medium", profitColor)}>
                                  {isPositive ? "+" : ""}
                                  {formatCurrencyByCode(profit.toString(), h.currency || "CNY")}
                                </p>
                                {cost.isPositive() ? (
                                  <p className={cn("text-[11px]", profitColor)}>
                                    {isPositive ? "+" : ""}
                                    {formatPercent(profit.div(cost).toNumber())}
                                  </p>
                                ) : hasActivity ? (
                                  <p className="text-[11px] text-emerald-600">
                                    已回本
                                    {cost.isNegative() ? (
                                      <span className="privacy-sensitive">
                                        {" · 净回收 "}
                                        {formatCurrencyByCode(
                                          cost.abs().toString(),
                                          h.currency || "CNY"
                                        )}
                                      </span>
                                    ) : (
                                      ""
                                    )}
                                  </p>
                                ) : (
                                  <p className="text-[11px] text-[#9AA2B1]">-</p>
                                )}
                              </div>
                            )
                          })()}
                        </td>
                        <td
                          className="px-6 py-4 text-right font-mono text-sm font-semibold text-[#14161A]"
                          onClick={(e) => e.stopPropagation()}
                        >
                          {editingValueId === h.id ? (
                            renderValuationEditor(h)
                          ) : (
                            <div>
                              <p className="privacy-sensitive">
                                {formatCurrencyByCode(h.value, h.currency || "CNY")}
                              </p>
                              {weightPct !== null && (
                                <p className="text-[11px] font-normal text-[#9AA2B1]">
                                  占比 {weightPct.toFixed(1)}%
                                </p>
                              )}
                            </div>
                          )}
                        </td>
                        <td
                          className="whitespace-nowrap px-6 py-4 text-right"
                          onClick={(e) => e.stopPropagation()}
                        >
                          {isHoldingAllAPIManaged(h) ? (
                            <div className="inline-flex items-center gap-1">
                              <span
                                className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700"
                                title="该持仓归属 API 自动同步账户，持仓数量由同步维护"
                              >
                                <Lock className="h-3 w-3" /> API 只读
                              </span>
                              <button
                                type="button"
                                onClick={() => openEditCostModal(h)}
                                className={cn(
                                  ACTION_PILL,
                                  "hover:bg-indigo-50 hover:text-indigo-700"
                                )}
                                title="手工覆盖期初/持仓成本价（后续同步将保留）"
                              >
                                改成本
                              </button>
                              {portfolios.length > 1 && (
                                <button
                                  type="button"
                                  onClick={() => openMoveModal(h)}
                                  className={cn(
                                    ACTION_PILL,
                                    "hover:bg-indigo-50 hover:text-indigo-700"
                                  )}
                                  title="将此 API 持仓分配到其他投资组合"
                                >
                                  换组合
                                </button>
                              )}
                            </div>
                          ) : (
                            <div className="inline-flex items-center gap-0.5">
                              <button
                                type="button"
                                onClick={() => setBuyingHolding(h)}
                                className={cn(
                                  ACTION_PILL,
                                  "hover:bg-emerald-50 hover:text-emerald-700"
                                )}
                                title="买入"
                              >
                                买入
                              </button>
                              {!h.symbol && (
                                <button
                                  type="button"
                                  onClick={() => {
                                    setEditingValueId(h.id)
                                    if (h.accounts && h.accounts.length > 1) {
                                      setEditingValueHoldingId(h.accounts[0].holdingId)
                                      setTempEditValue(h.accounts[0].value.toString())
                                    } else {
                                      setEditingValueHoldingId(h.accounts?.[0]?.holdingId || h.id)
                                      setTempEditValue(h.value.toString())
                                    }
                                  }}
                                  className={cn(ACTION_PILL, "hover:bg-sky-50 hover:text-sky-700")}
                                  title="更新估值"
                                >
                                  估值
                                </button>
                              )}
                              <button
                                type="button"
                                onClick={() => setSellingHolding(h)}
                                className={cn(
                                  ACTION_PILL,
                                  "hover:bg-orange-50 hover:text-orange-700"
                                )}
                                title="卖出"
                              >
                                卖出
                              </button>
                              <button
                                type="button"
                                onClick={() => setDividendHolding(h)}
                                className={cn(
                                  ACTION_PILL,
                                  "hover:bg-amber-50 hover:text-amber-700"
                                )}
                                title="分红"
                              >
                                分红
                              </button>
                              {canMoveHoldings && (
                                <button
                                  type="button"
                                  onClick={() => openMoveModal(h)}
                                  className={cn(
                                    ACTION_PILL,
                                    "hover:bg-indigo-50 hover:text-indigo-700"
                                  )}
                                  title="调整组合或账户"
                                >
                                  移动
                                </button>
                              )}
                              <button
                                type="button"
                                onClick={() => setDeletingHolding(h)}
                                className={ACTION_PILL_DANGER}
                                title="删除"
                              >
                                删除
                              </button>
                            </div>
                          )}
                        </td>
                      </tr>

                      {isExpanded && (
                        <HoldingExpandedDetail
                          holding={h}
                          groups={lotGroupsByHolding.get(h.id) || []}
                          collapsedAccounts={collapsedAccounts}
                          onToggleAccount={handleToggleAccount}
                          editingLotId={editingLotId}
                          onStartEditLot={setEditingLotId}
                          onCancelEditLot={handleCancelEditLot}
                          onSaveLot={saveEditLot}
                          onRequestDeleteLot={handleRequestDeleteLot}
                          dividends={expandedDividends}
                          onEditDividend={setEditingDividend}
                          onDeleteDividend={setDeletingDividend}
                          showToast={showToast}
                          readOnly={isHoldingAllAPIManaged(h)}
                          apiAccountIds={apiAccountIds}
                        />
                      )}
                    </React.Fragment>
                  )
                })
              )}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="divide-y divide-[#EEF0F4] bg-white">
          {holdings.length === 0 ? (
            <div className="px-4 py-12 text-center text-sm text-[#9AA2B1]">
              暂无资产明细，请在上方点击“录入资产”开始构建组合。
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
          ) : (
            filteredHoldings.map((h) => {
              const def = ASSET_DEFINITIONS[h.assetId]
              const isExpanded = expandedId === h.id
              const currency = h.currency || "CNY"
              const holdingMetrics = computeHoldingMetrics(h, displayCurrency, exchangeRates)
              const weightPct =
                portfolioTotalD.gt(0) &&
                holdingMetrics.hasDisplayRate &&
                holdingMetrics.valueDisplay.gt(0)
                  ? holdingMetrics.valueDisplay.div(portfolioTotalD).times(100).toNumber()
                  : null
              const value = toDecimal(h.value)
              const cost = toDecimal(h.cost)
              const hasFiniteNumbers =
                Number.isFinite(value.toNumber()) && Number.isFinite(cost.toNumber())
              const profit = value.minus(cost)
              const isPositive = profit.isPositive()
              const profitColor = profit.isZero()
                ? "text-[#767E8F]"
                : getProfitColor(isPositive, colorScheme)
              const hasCost = Boolean(h.cost && !cost.isZero())
              const hasDividends = toDecimal(h.totalDividends || "0").isPositive()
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
                        </div>
                        <p className="mt-0.5 truncate text-[11px] text-[#767E8F]">
                          {h.symbol ? `${h.name} · ${def.name}` : def.name}
                        </p>
                      </div>
                    </div>

                    <div className="shrink-0 text-right font-mono">
                      <p className="privacy-sensitive text-sm font-semibold text-[#14161A]">
                        {formatCurrencyByCode(h.value, currency)}
                      </p>
                      {weightPct !== null && (
                        <p className="text-[10px] text-[#9AA2B1]">占比 {weightPct.toFixed(1)}%</p>
                      )}
                      {hasFiniteNumbers ? (
                        <>
                          <p
                            className={cn(
                              "privacy-sensitive mt-0.5 text-xs font-medium",
                              profitColor
                            )}
                          >
                            {isPositive ? "+" : ""}
                            {formatCurrencyByCode(profit.toString(), currency)}
                          </p>
                          {cost.isPositive() ? (
                            <p className={cn("text-[11px]", profitColor)}>
                              {isPositive ? "+" : ""}
                              {formatPercent(profit.div(cost).toNumber())}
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
                        </>
                      ) : (
                        <p className="mt-0.5 text-xs text-[#9AA2B1]">-</p>
                      )}
                    </div>
                  </div>

                  {editingValueId === h.id && (
                    <div className="mt-2.5 rounded-xl border border-[#DCE0E8] bg-[#FAFBFD] p-2.5">
                      <p className="mb-1.5 text-[11px] font-medium text-[#5A6272]">更新当前估值</p>
                      {renderValuationEditor(h, true)}
                    </div>
                  )}

                  <div className="mt-2.5 grid grid-cols-2 gap-2 rounded-xl bg-[#FAFBFD] px-3 py-2 text-xs">
                    <div className="min-w-0">
                      <p className="text-[11px] text-[#767E8F]">净值 & 份额</p>
                      {h.symbol ? (
                        <p className="mt-0.5 truncate font-mono text-[#4B5262]">
                          {formatPrice(h.price, currency)}{" "}
                          <span className="text-[11px] text-[#9AA2B1]">
                            × {formatShares(h.shares)}
                          </span>
                        </p>
                      ) : toDecimal(h.shares).isPositive() ? (
                        <p className="mt-0.5 truncate font-mono text-[#4B5262]">
                          {formatPrice(toDecimal(h.value).div(h.shares).toString(), currency)}{" "}
                          <span className="text-[11px] text-[#9AA2B1]">
                            × {formatShares(h.shares)}
                          </span>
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
                              累计分红{" "}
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
                    {isHoldingAllAPIManaged(h) ? (
                      <div className="flex items-center gap-1.5">
                        <span
                          className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700"
                          title="该持仓归属 API 自动同步账户，持仓数量由同步维护"
                        >
                          <Lock className="h-3 w-3" /> API 托管只读
                        </span>
                        <button
                          type="button"
                          onClick={() => openEditCostModal(h)}
                          className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
                          title="手工覆盖期初/持仓成本价（后续同步将保留）"
                        >
                          改成本
                        </button>
                        {portfolios.length > 1 && (
                          <button
                            type="button"
                            onClick={() => openMoveModal(h)}
                            className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
                            title="将此 API 持仓分配到其他投资组合"
                          >
                            换组合
                          </button>
                        )}
                      </div>
                    ) : (
                      <>
                        <button
                          type="button"
                          onClick={() => setBuyingHolding(h)}
                          className={cn(ACTION_PILL, "hover:bg-emerald-50 hover:text-emerald-700")}
                          title="买入"
                        >
                          买入
                        </button>
                        {!h.symbol && (
                          <button
                            type="button"
                            onClick={() => {
                              setEditingValueId(h.id)
                              if (h.accounts && h.accounts.length > 1) {
                                setEditingValueHoldingId(h.accounts[0].holdingId)
                                setTempEditValue(h.accounts[0].value.toString())
                              } else {
                                setEditingValueHoldingId(h.accounts?.[0]?.holdingId || h.id)
                                setTempEditValue(h.value.toString())
                              }
                            }}
                            className={cn(ACTION_PILL, "hover:bg-sky-50 hover:text-sky-700")}
                            title="更新估值"
                          >
                            估值
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => setSellingHolding(h)}
                          className={cn(ACTION_PILL, "hover:bg-orange-50 hover:text-orange-700")}
                          title="卖出"
                        >
                          卖出
                        </button>
                        <button
                          type="button"
                          onClick={() => setDividendHolding(h)}
                          className={cn(ACTION_PILL, "hover:bg-amber-50 hover:text-amber-700")}
                          title="分红"
                        >
                          分红
                        </button>
                        {canMoveHoldings && (
                          <button
                            type="button"
                            onClick={() => openMoveModal(h)}
                            className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
                            title="调整组合或账户"
                          >
                            移动
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => setDeletingHolding(h)}
                          className={cn(ACTION_PILL_DANGER, "ml-auto")}
                          title="删除"
                        >
                          删除
                        </button>
                      </>
                    )}
                  </div>

                  {isExpanded && (
                    <div className="mt-3">
                      <HoldingExpandedDetailContent
                        holding={h}
                        groups={lotGroupsByHolding.get(h.id) || []}
                        collapsedAccounts={collapsedAccounts}
                        onToggleAccount={handleToggleAccount}
                        editingLotId={editingLotId}
                        onStartEditLot={setEditingLotId}
                        onCancelEditLot={handleCancelEditLot}
                        onSaveLot={saveEditLot}
                        onRequestDeleteLot={handleRequestDeleteLot}
                        dividends={expandedDividends}
                        onEditDividend={setEditingDividend}
                        onDeleteDividend={setDeletingDividend}
                        showToast={showToast}
                        readOnly={isHoldingAllAPIManaged(h)}
                        apiAccountIds={apiAccountIds}
                      />
                    </div>
                  )}
                </div>
              )
            })
          )}
        </div>
      )}

      {sellingHolding && (
        <SellModal
          portfolioId={portfolioId}
          holding={sellingHolding}
          displayCurrency={displayCurrency}
          onConfirm={handleSellConfirm}
          onClose={() => setSellingHolding(null)}
          accounts={accounts}
        />
      )}

      {buyingHolding && (
        <BuyModal
          portfolioId={portfolioId}
          holding={buyingHolding}
          onConfirm={handleBuyConfirm}
          onClose={() => setBuyingHolding(null)}
          accounts={accounts}
        />
      )}

      {dividendHolding && (
        <DividendModal
          portfolioId={portfolioId}
          holding={dividendHolding}
          onConfirm={handleDividendConfirm}
          onClose={() => setDividendHolding(null)}
        />
      )}

      {deletingHolding && (
        <ConfirmDialog
          title="删除资产"
          message={
            deletingHolding.accounts && deletingHolding.accounts.length > 1
              ? `确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}（包含全部 ${deletingHolding.accounts.length} 个账户的持仓）？此操作不可撤销。`
              : `确定删除 ${deletingHolding.name || deletingHolding.symbol || "此资产"}？此操作不可撤销。`
          }
          onConfirm={async () => {
            const ids = getHoldingIds(deletingHolding)
            setDeletingHolding(null)
            try {
              for (const hid of ids) {
                await onRemoveHolding(hid)
              }
            } catch (e) {
              showToast(e instanceof Error ? e.message : "删除资产失败", "error")
            }
          }}
          onCancel={() => setDeletingHolding(null)}
        />
      )}

      {deletingDividend && (
        <ConfirmDialog
          title="删除分红记录"
          message={`确定删除此分红记录？${deletingDividend.type === "reinvest" ? "再投资份额将被撤销。" : "可用资金将被扣除。"}此操作不可撤销。`}
          onConfirm={async () => {
            try {
              await api.deleteDividend(portfolioId, deletingDividend.id)
              setExpandedDividends((prev) => prev.filter((d) => d.id !== deletingDividend.id))
              const freshHoldings = await api.fetchHoldings(portfolioId)
              setHoldings(freshHoldings)
              await onRefreshAvailableFunds()
            } catch (e) {
              showToast(e instanceof Error ? e.message : "删除分红失败", "error")
            }
            setDeletingDividend(null)
          }}
          onCancel={() => setDeletingDividend(null)}
        />
      )}

      {editingCostHolding && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="w-full max-w-sm rounded-2xl border border-[#E6E9EF] bg-white p-5 shadow-xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-semibold text-[#14161A]">覆盖 API 持仓成本价</h3>
              <button
                type="button"
                onClick={() => setEditingCostHolding(null)}
                className="rounded-lg p-1 text-[#9AA2B1] hover:bg-[#F4F5F7] hover:text-[#14161A]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <p className="mt-1 text-xs text-[#5A6272]">
              {editingCostHolding.name || editingCostHolding.symbol}（
              {editingCostHolding.currency || "USD"}）。修改后将标记为手工成本覆盖，后续 API
              同步仅更新数量与行情，不再覆盖此成本价。
            </p>
            {editingCostHolding.accounts &&
              editingCostHolding.accounts.filter((a) => apiAccountIds.has(a.accountId)).length >
                1 && (
                <div className="mt-3">
                  <label className="mb-1 block text-xs font-medium text-[#5A6272]">目标账户</label>
                  <select
                    value={editingCostTargetId}
                    onChange={(e) => setEditingCostTargetId(e.target.value)}
                    className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
                  >
                    {editingCostHolding.accounts
                      .filter((a) => apiAccountIds.has(a.accountId))
                      .map((a) => (
                        <option key={a.holdingId} value={a.holdingId}>
                          {a.accountName}
                        </option>
                      ))}
                  </select>
                </div>
              )}
            <div className="mt-3">
              <label className="mb-1 block text-xs font-medium text-[#5A6272]">
                期初/持仓成本单价
              </label>
              <input
                type="number"
                inputMode="decimal"
                step="any"
                min="0"
                value={tempCostPrice}
                onChange={(e) => setTempCostPrice(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void handleSaveCostOverride()
                }}
                placeholder="请输入真实买入均价"
                className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 font-mono text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
                autoFocus
              />
            </div>
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setEditingCostHolding(null)}
                disabled={savingCost}
                className="rounded-xl border border-[#DCE0E8] bg-white px-4 py-2 text-xs font-medium text-[#4B5262] hover:bg-[#F4F5F7] disabled:opacity-50"
              >
                取消
              </button>
              <button
                type="button"
                onClick={() => void handleSaveCostOverride()}
                disabled={savingCost}
                className="rounded-xl bg-[#14161A] px-4 py-2 text-xs font-medium text-white hover:bg-[#2B303B] disabled:opacity-50"
              >
                {savingCost ? "保存中..." : "保存成本价"}
              </button>
            </div>
          </div>
        </div>
      )}

      {movingHolding && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="w-full max-w-sm rounded-2xl border border-[#E6E9EF] bg-white p-5 shadow-xl">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-semibold text-[#14161A]">调整持仓组合 / 账户</h3>
              <button
                type="button"
                onClick={() => setMovingHolding(null)}
                className="rounded-lg p-1 text-[#9AA2B1] hover:bg-[#F4F5F7] hover:text-[#14161A]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <p className="mt-1 text-xs text-[#5A6272]">
              {movingHolding.name || movingHolding.symbol}
              {movingHolding.symbol ? `（${movingHolding.symbol}）` : ""}
            </p>
            {(() => {
              const subs = movingHolding.accounts || []
              const currentSub = subs.find((a) => a.holdingId === movingTargetHoldingId)
              const currentAccId = currentSub?.accountId || movingHolding.accountId
              const isSelectedAPI = apiAccountIds.has(currentAccId)
              return (
                <>
                  {subs.length > 1 && (
                    <div className="mt-3">
                      <label className="mb-1 block text-xs font-medium text-[#5A6272]">
                        选择要调整的子持仓
                      </label>
                      <select
                        value={movingTargetHoldingId}
                        onChange={(e) => {
                          const nextId = e.target.value
                          setMovingTargetHoldingId(nextId)
                          const sub = subs.find((a) => a.holdingId === nextId)
                          if (sub) setMovingAccountId(sub.accountId)
                        }}
                        className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
                      >
                        {subs.map((a) => (
                          <option key={a.holdingId} value={a.holdingId}>
                            {a.accountName}
                            {apiAccountIds.has(a.accountId) ? " [API]" : ""}（
                            {formatShares(a.shares)}）
                          </option>
                        ))}
                      </select>
                    </div>
                  )}
                  {isSelectedAPI ? (
                    <p className="mt-3 rounded-lg bg-indigo-50 px-2.5 py-2 text-[11px] text-indigo-800">
                      API
                      托管持仓不可更换账户，仅支持调整所属投资组合（后续同步将保留新的组合归属）。
                    </p>
                  ) : (
                    manualAccounts.length > 0 && (
                      <div className="mt-3">
                        <label className="mb-1 block text-xs font-medium text-[#5A6272]">
                          所属账户
                        </label>
                        <select
                          value={movingAccountId}
                          onChange={(e) => setMovingAccountId(e.target.value)}
                          className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
                        >
                          {manualAccounts.map((acc) => (
                            <option key={acc.id} value={acc.id}>
                              {acc.name}
                            </option>
                          ))}
                        </select>
                      </div>
                    )
                  )}
                </>
              )
            })()}
            {portfolios.length > 0 && (
              <div className="mt-3">
                <label className="mb-1 block text-xs font-medium text-[#5A6272]">所属组合</label>
                <select
                  value={movingPortfolioId}
                  onChange={(e) => setMovingPortfolioId(e.target.value)}
                  className="w-full rounded-xl border border-[#DCE0E8] bg-white px-3 py-2 text-sm text-[#14161A] focus:border-indigo-500 focus:outline-none"
                >
                  {portfolios.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                      {p.id === portfolioId ? "（当前）" : ""}
                    </option>
                  ))}
                </select>
              </div>
            )}
            {movingPortfolioId && movingPortfolioId !== portfolioId && (
              <p className="mt-2.5 rounded-lg bg-amber-50 px-2.5 py-2 text-[11px] text-amber-800">
                跨组合迁移会一并迁移该持仓关联的分红记录，不会变动原组合的可用资金余额。
              </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setMovingHolding(null)}
                disabled={savingMove}
                className="rounded-xl border border-[#DCE0E8] bg-white px-4 py-2 text-xs font-medium text-[#4B5262] hover:bg-[#F4F5F7] disabled:opacity-50"
              >
                取消
              </button>
              <button
                type="button"
                onClick={() => void handleSaveMove()}
                disabled={savingMove}
                className="rounded-xl bg-[#14161A] px-4 py-2 text-xs font-medium text-white hover:bg-[#2B303B] disabled:opacity-50"
              >
                {savingMove ? "保存中..." : "确认调整"}
              </button>
            </div>
          </div>
        </div>
      )}

      {deletingLot && (
        <ConfirmDialog
          title="删除交易记录"
          message="确定删除此交易记录？此操作不可撤销。"
          onConfirm={async () => {
            await deleteEditLot(deletingLot.holdingId, deletingLot.holding, deletingLot.lotId)
            setDeletingLot(null)
          }}
          onCancel={() => setDeletingLot(null)}
        />
      )}

      {editingDividend &&
        (() => {
          const h = holdings.find((item) => getHoldingIds(item).includes(editingDividend.holdingId))
          if (!h) return null
          return (
            <DividendModal
              portfolioId={portfolioId}
              holding={h}
              dividend={editingDividend}
              onConfirm={async () => {
                setEditingDividend(null)
                try {
                  const freshDividends = await fetchMergedDividends(portfolioId, getHoldingIds(h))
                  setExpandedDividends(freshDividends)
                  const freshHoldings = await api.fetchHoldings(portfolioId)
                  setHoldings(freshHoldings)
                  await onRefreshAvailableFunds()
                } catch (e) {
                  showToast(e instanceof Error ? e.message : "刷新分红记录失败", "error")
                }
              }}
              onClose={() => setEditingDividend(null)}
            />
          )
        })()}
    </div>
  )
}
