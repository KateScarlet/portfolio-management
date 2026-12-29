import React, { useState, useCallback, useEffect, useMemo, useRef } from "react"
import { Plus, RefreshCw, Tag as TagIcon } from "lucide-react"
import type {
  Account,
  AssetId,
  ColorScheme,
  Dividend,
  Holding,
  HoldingLot,
  MergedHolding,
  Portfolio,
  Tag,
} from "../types"
import { cn, toDecimal } from "../utils"
import * as api from "../api"
import AddHoldingForm from "./AddHoldingForm"
import BuyModal from "./BuyModal"
import SellModal from "./SellModal"
import DividendModal from "./DividendModal"
import ConfirmDialog from "./ConfirmDialog"
import HoldingTagModal from "./tags/HoldingTagModal"
import { useToast } from "./toast-context"
import { useMediaQuery } from "../hooks/useMediaQuery"
import EditCostModal from "./holdings/EditCostModal"
import HoldingsMobileList from "./holdings/HoldingsMobileList"
import HoldingsTable from "./holdings/HoldingsTable"
import HoldingsToolbar from "./holdings/HoldingsToolbar"
import MoveHoldingModal from "./holdings/MoveHoldingModal"
import { buildLotGroupsByHolding } from "./holdings/display"
import {
  DEFAULT_HOLDINGS_FILTER,
  type HoldingsFilterState,
  type HoldingsSortField,
  extractHoldingsFilterOptions,
  filterAndSortHoldings,
  hasActiveHoldingsFilter,
  summarizeHoldings,
} from "./holdings/query"
import { getHoldingIds, parseNonNegativeDecimal } from "./holdings/utils"
import {
  BADGE_NEUTRAL,
  BTN_PRIMARY,
  BTN_SECONDARY,
  CARD_CLASS,
  CARD_HEADER_CLASS,
  SECTION_TITLE_CLASS,
} from "./ui/styles"

interface HoldingsManagerProps {
  portfolioId: string
  holdings: MergedHolding[]
  setHoldings: React.Dispatch<React.SetStateAction<MergedHolding[]>>
  total: string
  onAddHolding: (holding: Omit<Holding, "id">) => Promise<void>
  onUpdateHolding: (id: string, updates: Partial<Holding>) => void | Promise<void>
  onRemoveHolding: (id: string) => void | Promise<void>
  colorScheme: ColorScheme
  displayCurrency: string
  onRefreshAvailableFunds: () => Promise<void>
  onSyncComplete: (status: { lastSyncAt: string; lastSyncErr?: string; syncing: boolean }) => void
  accounts?: Account[]
  portfolios?: Portfolio[]
  exchangeRates?: Record<string, string>
  assetFilter?: AssetId | "all"
  onAssetFilterChange?: (next: AssetId | "all") => void
  tags?: Tag[]
  tagFilter?: string
  onTagFilterChange?: (next: string) => void
  onManageTags?: (initialTab?: "tags" | "targets") => void
  onSaveHoldingTags?: (holdingIds: string[], tagIds: string[]) => Promise<void>
  onQuickCreateTag?: (payload: { name: string; groupName?: string; color?: string }) => Promise<Tag>
}

export default function HoldingsManager({
  portfolioId,
  holdings,
  setHoldings,
  total,
  onAddHolding,
  onUpdateHolding,
  onRemoveHolding,
  colorScheme,
  displayCurrency,
  onRefreshAvailableFunds,
  onSyncComplete,
  accounts = [],
  portfolios = [],
  exchangeRates = {},
  assetFilter,
  onAssetFilterChange,
  tags = [],
  tagFilter,
  onTagFilterChange,
  onManageTags,
  onSaveHoldingTags,
  onQuickCreateTag,
}: HoldingsManagerProps) {
  const { showToast } = useToast()
  const isDesktop = useMediaQuery("(min-width: 768px)")
  const [filter, setFilter] = useState<HoldingsFilterState>(DEFAULT_HOLDINGS_FILTER)
  const [isAdding, setIsAdding] = useState(false)
  const [syncingPortfolioId, setSyncingPortfolioId] = useState<string | null>(null)
  const syncing = syncingPortfolioId === portfolioId
  const activePortfolioIdRef = useRef(portfolioId)
  const holdingsReqSeqRef = useRef(0)
  const syncingReqSeqRef = useRef(0)
  useEffect(() => {
    activePortfolioIdRef.current = portfolioId
    holdingsReqSeqRef.current++
  }, [portfolioId])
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
  const [movingHolding, setMovingHolding] = useState<MergedHolding | null>(null)
  const [taggingHolding, setTaggingHolding] = useState<MergedHolding | null>(null)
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
  const canReassignPortfolio = portfolios.length > 1

  const isHoldingAllAPIManaged = useCallback(
    (h: MergedHolding) => {
      if (h.accounts && h.accounts.length > 0) {
        return h.accounts.every((a) => apiAccountIds.has(a.accountId))
      }
      return apiAccountIds.has(h.accountId)
    },
    [apiAccountIds]
  )

  const getManualHoldingIds = useCallback(
    (h: MergedHolding) => {
      if (h.accounts && h.accounts.length > 0) {
        return h.accounts.filter((a) => !apiAccountIds.has(a.accountId)).map((a) => a.holdingId)
      }
      return apiAccountIds.has(h.accountId) ? [] : [h.id]
    },
    [apiAccountIds]
  )

  const refreshHoldings = useCallback(
    async (errorFallback: string) => {
      const pid = portfolioId
      const seq = ++holdingsReqSeqRef.current
      try {
        const freshHoldings = await api.fetchHoldings(pid)
        if (activePortfolioIdRef.current !== pid || seq !== holdingsReqSeqRef.current) return
        setHoldings(freshHoldings)
      } catch (e) {
        if (activePortfolioIdRef.current !== pid) return
        showToast(e instanceof Error ? e.message : errorFallback, "error")
      }
      if (activePortfolioIdRef.current !== pid) return
      await onRefreshAvailableFunds()
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const handleSaveMove = useCallback(
    async (targetHoldingId: string, updates: Partial<Holding>) => {
      if (!movingHolding) return
      try {
        await onUpdateHolding(targetHoldingId, updates)
        if (updates.portfolioId) {
          await onRefreshAvailableFunds()
        }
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
      }
    },
    [expandedId, movingHolding, onUpdateHolding, onRefreshAvailableFunds, showToast]
  )

  const handleSaveCostOverride = useCallback(
    async (targetHoldingId: string, costPrice: string) => {
      const pid = portfolioId
      const seq = ++holdingsReqSeqRef.current
      try {
        await api.updateHolding(pid, targetHoldingId, { costPrice })
        if (activePortfolioIdRef.current !== pid) return
        const freshHoldings = await api.fetchHoldings(pid)
        if (activePortfolioIdRef.current !== pid || seq !== holdingsReqSeqRef.current) return
        setHoldings(freshHoldings)
        await onRefreshAvailableFunds()
        if (activePortfolioIdRef.current !== pid) return
        showToast("已更新 API 持仓成本价（后续同步将保留该成本）", "success")
        setEditingCostHolding(null)
      } catch (e) {
        if (activePortfolioIdRef.current !== pid) return
        showToast(e instanceof Error ? e.message : "更新成本价失败", "error")
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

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
    const pid = portfolioId
    const seq = ++holdingsReqSeqRef.current
    const syncSeq = ++syncingReqSeqRef.current
    setSyncingPortfolioId(pid)
    try {
      const status = await api.triggerSync(pid)
      if (activePortfolioIdRef.current !== pid) return
      onSyncComplete(status)
      const freshHoldings = await api.fetchHoldings(pid)
      if (activePortfolioIdRef.current !== pid || seq !== holdingsReqSeqRef.current) return
      setHoldings(freshHoldings)
    } catch (e) {
      if (activePortfolioIdRef.current !== pid) return
      showToast(e instanceof Error ? e.message : "同步价格失败", "error")
    } finally {
      if (syncSeq === syncingReqSeqRef.current) {
        setSyncingPortfolioId(null)
      }
    }
  }, [onSyncComplete, setHoldings, portfolioId, showToast])

  const saveEditLot = useCallback(
    async (
      targetHoldingId: string,
      _h: Holding,
      lotId: string,
      updatedFields: Partial<HoldingLot>
    ): Promise<boolean> => {
      const pid = portfolioId
      const seq = ++holdingsReqSeqRef.current
      try {
        await api.updateLot(pid, targetHoldingId, lotId, updatedFields)
        if (activePortfolioIdRef.current !== pid) return true
        const freshHoldings = await api.fetchHoldings(pid)
        if (activePortfolioIdRef.current !== pid || seq !== holdingsReqSeqRef.current) return true
        setHoldings(freshHoldings)
        await onRefreshAvailableFunds()
        if (activePortfolioIdRef.current !== pid) return true
        setEditingLotId(null)
        return true
      } catch (e) {
        if (activePortfolioIdRef.current !== pid) return false
        showToast(e instanceof Error ? e.message : "更新交易记录失败", "error")
        return false
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const deleteEditLot = useCallback(
    async (targetHoldingId: string, _h: Holding, lotId: string) => {
      const pid = portfolioId
      const seq = ++holdingsReqSeqRef.current
      try {
        await api.deleteLot(pid, targetHoldingId, lotId)
        if (activePortfolioIdRef.current !== pid) return
        const freshHoldings = await api.fetchHoldings(pid)
        if (activePortfolioIdRef.current !== pid || seq !== holdingsReqSeqRef.current) return
        setHoldings(freshHoldings)
        setEditingLotId(null)
        await onRefreshAvailableFunds()
      } catch (e) {
        if (activePortfolioIdRef.current !== pid) return
        showToast(e instanceof Error ? e.message : "删除交易记录失败", "error")
      }
    },
    [portfolioId, setHoldings, onRefreshAvailableFunds, showToast]
  )

  const handleTradeConfirm = useCallback(() => refreshHoldings("刷新持仓失败"), [refreshHoldings])

  const handleDividendConfirm = useCallback(
    async (savedDividend: Dividend) => {
      if (expandedHoldingIdsKey.split(",").includes(savedDividend.holdingId)) {
        setExpandedDividends((current) =>
          [savedDividend, ...current.filter((item) => item.id !== savedDividend.id)].sort(
            (a, b) => new Date(b.paymentDate).getTime() - new Date(a.paymentDate).getTime()
          )
        )
      }
      await refreshHoldings("刷新持仓失败")
    },
    [expandedHoldingIdsKey, refreshHoldings]
  )

  const handleStartEditValue = useCallback((h: MergedHolding) => {
    setEditingValueId(h.id)
    if (h.accounts && h.accounts.length > 1) {
      setEditingValueHoldingId(h.accounts[0].holdingId)
      setTempEditValue(h.accounts[0].value.toString())
    } else {
      setEditingValueHoldingId(h.accounts?.[0]?.holdingId || h.id)
      setTempEditValue(h.value.toString())
    }
  }, [])

  const handleSaveEditValue = useCallback(
    async (h: MergedHolding) => {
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
    },
    [editingValueHoldingId, onUpdateHolding, showToast, tempEditValue]
  )

  const handleCancelEditValue = useCallback(() => {
    setEditingValueId(null)
    setEditingValueHoldingId(null)
  }, [])

  const handleToggleExpand = useCallback((id: string) => {
    setExpandedId((prev) => (prev === id ? null : id))
  }, [])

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

  const handleHideHolding = useCallback(
    async (h: MergedHolding) => {
      const apiIds =
        h.accounts && h.accounts.length > 0
          ? h.accounts.filter((a) => apiAccountIds.has(a.accountId)).map((a) => a.holdingId)
          : [h.id]
      if (apiIds.length === 0) return
      try {
        for (const hid of apiIds) {
          await onUpdateHolding(hid, { hidden: true })
        }
        await onRefreshAvailableFunds()
        showToast(
          `已隐藏 ${h.symbol || h.name || "该资产"}，不计入总资产与统计（可在账户视图或编辑账户中恢复）`,
          "success"
        )
      } catch (e) {
        showToast(e instanceof Error ? e.message : "隐藏资产失败", "error")
      }
    },
    [apiAccountIds, onUpdateHolding, onRefreshAvailableFunds, showToast]
  )

  const filterOptions = useMemo(
    () => extractHoldingsFilterOptions(holdings, accounts),
    [holdings, accounts]
  )
  const effectiveFilter = useMemo<HoldingsFilterState>(
    () => ({
      ...filter,
      assetId: assetFilter ?? filter.assetId,
      tagId: tagFilter ?? filter.tagId,
      currency: filterOptions.currencies.includes(filter.currency) ? filter.currency : "all",
      accountId: filterOptions.accountOptions.some((a) => a.id === filter.accountId)
        ? filter.accountId
        : "all",
    }),
    [filter, assetFilter, tagFilter, filterOptions.currencies, filterOptions.accountOptions]
  )
  const filteredHoldings = useMemo(
    () => filterAndSortHoldings(holdings, effectiveFilter, displayCurrency, exchangeRates),
    [holdings, effectiveFilter, displayCurrency, exchangeRates]
  )
  const filteredSummary = useMemo(
    () => summarizeHoldings(filteredHoldings, displayCurrency, exchangeRates),
    [filteredHoldings, displayCurrency, exchangeRates]
  )
  const lotGroupsByHolding = useMemo(() => buildLotGroupsByHolding(holdings), [holdings])
  const isFiltered = hasActiveHoldingsFilter(effectiveFilter)
  const portfolioTotalD = useMemo(() => toDecimal(total), [total])

  const handleFilterChange = useCallback(
    (patch: Partial<HoldingsFilterState>) => {
      if (patch.assetId !== undefined && onAssetFilterChange) {
        onAssetFilterChange(patch.assetId)
      }
      if (patch.tagId !== undefined && onTagFilterChange) {
        onTagFilterChange(patch.tagId)
      }
      setFilter((prev) => ({ ...prev, ...patch }))
    },
    [onAssetFilterChange, onTagFilterChange]
  )

  const handleResetFilter = useCallback(() => {
    if (onAssetFilterChange) {
      onAssetFilterChange("all")
    }
    if (onTagFilterChange) {
      onTagFilterChange("all")
    }
    setFilter(DEFAULT_HOLDINGS_FILTER)
  }, [onAssetFilterChange, onTagFilterChange])

  const handleSelectTag = useCallback(
    (tagId: string) => {
      const next = effectiveFilter.tagId === tagId ? "all" : tagId
      if (onTagFilterChange) onTagFilterChange(next)
      setFilter((prev) => ({ ...prev, tagId: next }))
    },
    [effectiveFilter.tagId, onTagFilterChange]
  )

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

  const sharedListProps = {
    totalHoldingsCount: holdings.length,
    filteredHoldings,
    onResetFilter: handleResetFilter,
    colorScheme,
    displayCurrency,
    exchangeRates,
    portfolioTotalD,
    expandedId,
    onToggleExpand: handleToggleExpand,
    lotGroupsByHolding,
    collapsedAccounts,
    onToggleAccount: handleToggleAccount,
    editingValueId,
    editingValueHoldingId,
    tempEditValue,
    onStartEditValue: handleStartEditValue,
    onEditingHoldingIdChange: (holdingId: string, nextValue: string) => {
      setEditingValueHoldingId(holdingId)
      setTempEditValue(nextValue)
    },
    onTempEditValueChange: setTempEditValue,
    onSaveEditValue: (h: MergedHolding) => void handleSaveEditValue(h),
    onCancelEditValue: handleCancelEditValue,
    editingLotId,
    onStartEditLot: setEditingLotId,
    onCancelEditLot: handleCancelEditLot,
    onSaveLot: saveEditLot,
    onRequestDeleteLot: handleRequestDeleteLot,
    expandedDividends,
    onEditDividend: setEditingDividend,
    onDeleteDividend: setDeletingDividend,
    showToast,
    apiAccountIds,
    isHoldingAllAPIManaged,
    canMoveHoldings,
    canReassignPortfolio,
    onBuy: setBuyingHolding,
    onSell: setSellingHolding,
    onDividend: setDividendHolding,
    onEditCost: setEditingCostHolding,
    onEditTags: onSaveHoldingTags ? setTaggingHolding : undefined,
    onSelectTag: tags.length > 0 ? handleSelectTag : undefined,
    onMove: setMovingHolding,
    onHide: (h: MergedHolding) => void handleHideHolding(h),
    onDelete: setDeletingHolding,
  }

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
          {onManageTags && (
            <button
              type="button"
              onClick={() => onManageTags("tags")}
              className={cn(
                BTN_SECONDARY,
                "h-9 flex-1 whitespace-nowrap px-2.5 text-xs sm:h-8 sm:flex-none sm:px-3"
              )}
            >
              <TagIcon className="h-3.5 w-3.5" />
              标签管理
            </button>
          )}
          <button
            type="button"
            onClick={() => void syncAllPrices()}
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
            onClick={() => setIsAdding(true)}
            className={cn(
              BTN_PRIMARY,
              "h-9 flex-1 whitespace-nowrap px-3 text-xs sm:h-8 sm:flex-none sm:px-3.5"
            )}
          >
            <Plus className="h-3.5 w-3.5" />
            录入资产
          </button>
        </div>
      </div>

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
          tags={tags}
          tagCounts={filterOptions.tagCounts}
          untaggedCount={filterOptions.untaggedCount}
          showAccountFilter={true}
          displayCurrency={displayCurrency}
          filteredSummary={{
            totalDisplay: filteredSummary.totalDisplay.toString(),
            allRatesAvailable: filteredSummary.allRatesAvailable,
          }}
        />
      )}

      {isDesktop ? (
        <HoldingsTable
          {...sharedListProps}
          filter={effectiveFilter}
          onHeaderSort={handleHeaderSort}
        />
      ) : (
        <HoldingsMobileList {...sharedListProps} />
      )}

      {sellingHolding && (
        <SellModal
          portfolioId={portfolioId}
          holding={sellingHolding}
          displayCurrency={displayCurrency}
          onConfirm={handleTradeConfirm}
          onClose={() => setSellingHolding(null)}
          accounts={accounts}
        />
      )}

      {buyingHolding && (
        <BuyModal
          portfolioId={portfolioId}
          holding={buyingHolding}
          onConfirm={handleTradeConfirm}
          onClose={() => setBuyingHolding(null)}
          accounts={accounts}
        />
      )}

      {dividendHolding && (
        <DividendModal
          portfolioId={portfolioId}
          holding={dividendHolding}
          accounts={accounts}
          onConfirm={handleDividendConfirm}
          onClose={() => setDividendHolding(null)}
        />
      )}

      {deletingHolding && (
        <ConfirmDialog
          title="删除资产"
          message={(() => {
            const manualIds = getManualHoldingIds(deletingHolding)
            const hasAPIAccounts = Boolean(
              deletingHolding.accounts?.some((a) => apiAccountIds.has(a.accountId))
            )
            const label = deletingHolding.name || deletingHolding.symbol || "此资产"
            if (hasAPIAccounts) {
              return `确定删除 ${label} 的手工账户持仓（共 ${manualIds.length} 个手工账户）？API 托管账户持仓将保留。此操作不可撤销。`
            }
            if (deletingHolding.accounts && deletingHolding.accounts.length > 1) {
              return `确定删除 ${label}（包含全部 ${deletingHolding.accounts.length} 个账户的持仓）？此操作不可撤销。`
            }
            return `确定删除 ${label}？此操作不可撤销。`
          })()}
          onConfirm={async () => {
            const ids = getManualHoldingIds(deletingHolding)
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
        <EditCostModal
          key={editingCostHolding.id}
          holding={editingCostHolding}
          apiAccountIds={apiAccountIds}
          onSave={handleSaveCostOverride}
          onClose={() => setEditingCostHolding(null)}
          onInvalidInput={(msg) => showToast(msg, "error")}
        />
      )}

      {taggingHolding && onSaveHoldingTags && (
        <HoldingTagModal
          key={taggingHolding.id}
          holding={taggingHolding}
          allTags={tags}
          onSave={async (tagIds) => {
            await onSaveHoldingTags(getHoldingIds(taggingHolding), tagIds)
          }}
          onQuickCreateTag={onQuickCreateTag}
          onClose={() => setTaggingHolding(null)}
        />
      )}

      {movingHolding && (
        <MoveHoldingModal
          key={movingHolding.id}
          holding={movingHolding}
          portfolioId={portfolioId}
          manualAccounts={manualAccounts}
          portfolios={portfolios}
          apiAccountIds={apiAccountIds}
          onSave={handleSaveMove}
          onClose={() => setMovingHolding(null)}
        />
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
              accounts={accounts}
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

      {isAdding && (
        <AddHoldingForm
          onAddHolding={onAddHolding}
          onClose={() => setIsAdding(false)}
          accounts={accounts}
          tags={tags}
        />
      )}
    </div>
  )
}
