import { useState, useEffect, useCallback, useMemo, useRef } from "react"
import Decimal from "decimal.js"
import { LoaderCircle } from "lucide-react"
import { usePortfolio } from "./usePortfolio"
import { useExchangeRates } from "./useExchangeRates"
import { useCardLayout } from "./hooks/useCardLayout"
import { usePrivacyMode } from "./hooks/usePrivacyMode"
import { useSSE } from "./hooks/useSSE"
import type { PortfolioCardId } from "./lib/cardLayout"
import { formatAutoSnapshotLabel, parseSettings, serializeSettings } from "./lib/settingsCodec"
import { applyPriceUpdatesToHoldings } from "./lib/sseHoldings"
import { computePortfolioTagBreakdown } from "./lib/tagAnalytics"
import {
  DEFAULT_SETTINGS,
  createZeroAssetRecord,
  type Account,
  type AssetId,
  type AvailableFund,
  type Holding,
  type Portfolio,
  type PortfolioSummary,
  type PortfolioTagTarget,
  type Settings,
  type SyncStatus,
  type Tag,
  type UserInfo,
} from "./types"
import type {
  PriceUpdatedData,
  SSEEvent,
  SnapshotCreatedData,
  SyncCompletedData,
  SyncFailedData,
} from "./types/events"
import * as api from "./api"
import { toDecimal } from "./utils"
import AccountManager from "./components/AccountManager"
import AccountView from "./components/AccountView"
import AppHeader from "./components/AppHeader"
import Dashboard from "./components/Dashboard"
import HistoryPanel from "./components/HistoryPanel"
import HoldingsManager from "./components/HoldingsManager"
import LoginPage from "./components/LoginPage"
import PerformancePanel from "./components/PerformancePanel"
import PortfolioCardGrid from "./components/PortfolioCardGrid"
import PortfolioManager from "./components/PortfolioManager"
import RebalancePanel from "./components/RebalancePanel"
import SetupWizard from "./components/SetupWizard"
import SummaryDashboard from "./components/SummaryDashboard"
import TagManagerModal from "./components/tags/TagManagerModal"

const STORAGE_KEY = "selectedPortfolioId"
const ACCOUNT_STORAGE_KEY = "selectedAccountId"
const EMPTY_FUNDS: AvailableFund[] = []
const EMPTY_TAG_TARGETS: PortfolioTagTarget[] = []

function getStoredViewMode(): "portfolio" | "account" {
  try {
    const value = localStorage.getItem("viewMode")
    return value === "account" || value === "portfolio" ? value : "portfolio"
  } catch {
    return "portfolio"
  }
}

function getStoredItem(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function setStoredItem(key: string, id: string | null) {
  try {
    if (id) {
      localStorage.setItem(key, id)
    } else {
      localStorage.removeItem(key)
    }
  } catch {
    // Ignore localStorage errors
  }
}

export default function App() {
  const [setupMode, setSetupMode] = useState<boolean | null>(null)
  const [user, setUser] = useState<UserInfo | null>(null)
  const [authChecked, setAuthChecked] = useState(false)
  const [portfolios, setPortfolios] = useState<Portfolio[]>([])
  const [currentPortfolio, setCurrentPortfolioState] = useState<Portfolio | null>(null)
  const [showPortfolioManager, setShowPortfolioManager] = useState(false)
  const [viewMode, setViewMode] = useState<"portfolio" | "account">(() => getStoredViewMode())
  const [accounts, setAccounts] = useState<Account[]>([])
  const [currentAccount, setCurrentAccount] = useState<Account | null>(null)
  const [showAccountManager, setShowAccountManager] = useState(false)
  const accountsLoadedRef = useRef(false)
  const [showSummary, setShowSummary] = useState(false)
  const [summary, setSummary] = useState<PortfolioSummary | null>(null)
  const [summaryLoading, setSummaryLoading] = useState(false)
  const [summaryError, setSummaryError] = useState("")
  const [settingsState, setSettingsState] = useState<{
    portfolioId: string
    value: Settings
  } | null>(null)
  const [syncStatusState, setSyncStatusState] = useState<{
    portfolioId: string
    status: SyncStatus
  } | null>(null)
  const [availableFundsState, setAvailableFundsState] = useState<{
    portfolioId: string
    value: AvailableFund[]
  } | null>(null)
  const [fundPrincipalState, setFundPrincipalState] = useState<{
    portfolioId: string
    value: AvailableFund[]
  } | null>(null)
  const [holdingsAssetFilter, setHoldingsAssetFilter] = useState<AssetId | "all">("all")
  const [holdingsTagFilter, setHoldingsTagFilter] = useState<string>("all")
  const [tags, setTags] = useState<Tag[]>([])
  const [tagTargetsState, setTagTargetsState] = useState<{
    portfolioId: string
    value: PortfolioTagTarget[]
  } | null>(null)
  const activePortfolioIdRef = useRef<string | null>(currentPortfolio?.id ?? null)
  const fundsReqSeqRef = useRef(0)

  const settings =
    currentPortfolio && settingsState?.portfolioId === currentPortfolio.id
      ? settingsState.value
      : DEFAULT_SETTINGS
  const availableFunds =
    currentPortfolio && availableFundsState?.portfolioId === currentPortfolio.id
      ? availableFundsState.value
      : EMPTY_FUNDS
  const fundPrincipal =
    currentPortfolio && fundPrincipalState?.portfolioId === currentPortfolio.id
      ? fundPrincipalState.value
      : EMPTY_FUNDS
  const tagTargets =
    currentPortfolio && tagTargetsState?.portfolioId === currentPortfolio.id
      ? tagTargetsState.value
      : EMPTY_TAG_TARGETS
  const [tagManagerState, setTagManagerState] = useState<{
    open: boolean
    initialTab: "tags" | "targets"
  }>({ open: false, initialTab: "tags" })
  const [settingsReloadNonce, setSettingsReloadNonce] = useState(0)
  const [accountViewRefreshNonce, setAccountViewRefreshNonce] = useState(0)
  const holdingsSectionRef = useRef<HTMLDivElement>(null)

  const userId = user?.id
  const { privacyMode, togglePrivacyMode } = usePrivacyMode()
  const {
    cardLayout,
    editingLayout,
    setEditingLayout,
    layoutSaving,
    layoutSaveError,
    draggingCardId,
    setDraggingCardId,
    dragOverCardId,
    setDragOverCardId,
    applyCachedLayout,
    updateCardLayout,
    resetCardLayout,
  } = useCardLayout(userId, settingsReloadNonce)

  const syncStatus =
    currentPortfolio && syncStatusState?.portfolioId === currentPortfolio.id
      ? syncStatusState.status
      : null

  useEffect(() => {
    try {
      localStorage.setItem("viewMode", viewMode)
    } catch {
      // Ignore localStorage errors
    }
  }, [viewMode])

  useEffect(() => {
    if (currentAccount) {
      setStoredItem(ACCOUNT_STORAGE_KEY, currentAccount.id)
    } else if (accountsLoadedRef.current) {
      setStoredItem(ACCOUNT_STORAGE_KEY, null)
    }
  }, [currentAccount])

  useEffect(() => {
    if (accounts.length > 0) {
      accountsLoadedRef.current = true
    }
  }, [accounts])

  const setCurrentPortfolio = useCallback(
    (portfolio: Portfolio | null | ((prev: Portfolio | null) => Portfolio | null)) => {
      setCurrentPortfolioState((prev) => {
        const next = typeof portfolio === "function" ? portfolio(prev) : portfolio
        setStoredItem(STORAGE_KEY, next?.id || null)
        return next
      })
    },
    []
  )

  const {
    holdings,
    setHoldings,
    history,
    loading,
    addHolding,
    updateHolding,
    removeHolding,
    saveRecord,
    prependRecord,
    deleteRecord,
    refetchHoldings,
    refetchAll,
  } = usePortfolio(currentPortfolio?.id || null, settings.displayCurrency)

  const trackedCurrenciesKey = useMemo(
    () =>
      [
        ...new Set([
          ...holdings.map((h) => h.currency).filter(Boolean),
          ...fundPrincipal.map((p) => p.currency).filter(Boolean),
        ]),
      ]
        .sort()
        .join(","),
    [holdings, fundPrincipal]
  )

  const trackedCurrencies = useMemo(
    () => (trackedCurrenciesKey ? trackedCurrenciesKey.split(",") : []),
    [trackedCurrenciesKey]
  )

  const exchangeRates = useExchangeRates(
    availableFunds,
    trackedCurrencies,
    settings.displayCurrency
  )

  const assets = useMemo(() => {
    const result = createZeroAssetRecord()
    holdings.forEach((h) => {
      if (h.currency !== settings.displayCurrency && !exchangeRates[h.currency]) return
      if (!(h.assetId in result)) return
      const rate = h.currency === settings.displayCurrency ? "1" : exchangeRates[h.currency]
      const convertedValue = toDecimal(h.value).times(rate)
      result[h.assetId] = toDecimal(result[h.assetId]).plus(convertedValue).toString()
    })
    return result
  }, [holdings, settings.displayCurrency, exchangeRates])

  const totalFundsDisplay = useMemo(
    () =>
      availableFunds.reduce((sum, f) => {
        const rate = exchangeRates[f.currency]
        return rate ? sum.plus(toDecimal(f.amount).times(rate)) : sum
      }, new Decimal(0)),
    [availableFunds, exchangeRates]
  )

  const analyticsRefreshToken = useMemo(() => {
    const holdingsKey = holdings
      .map((h) => `${h.id}:${h.currency}:${h.value}`)
      .sort()
      .join(",")
    const fundsKey = availableFunds
      .map((f) => `${f.currency}:${f.amount}`)
      .sort()
      .join(",")
    const principalKey = fundPrincipal
      .map((p) => `${p.currency}:${p.amount}`)
      .sort()
      .join(",")
    return `${history.length}:${history[0]?.id ?? ""}:${holdingsKey}:${fundsKey}:${principalKey}`
  }, [history, holdings, availableFunds, fundPrincipal])

  const loadTags = useCallback(async () => {
    try {
      const list = await api.fetchTags()
      setTags(list)
    } catch (e) {
      console.error("Failed to load tags", e)
    }
  }, [])

  const handleRefreshAvailableFunds = useCallback(async () => {
    if (!currentPortfolio) return
    const targetPortfolioId = currentPortfolio.id
    const reqSeq = ++fundsReqSeqRef.current
    try {
      const [funds, principalItems] = await Promise.all([
        api.fetchAvailableFunds(targetPortfolioId),
        api.fetchFundPrincipal(targetPortfolioId),
      ])
      if (activePortfolioIdRef.current !== targetPortfolioId || reqSeq !== fundsReqSeqRef.current) {
        return
      }
      setAvailableFundsState({ portfolioId: targetPortfolioId, value: funds })
      setFundPrincipalState({ portfolioId: targetPortfolioId, value: principalItems })
    } catch (e) {
      console.error("Failed to refresh available funds", e)
    }
  }, [currentPortfolio])

  const handleSSEEvent = useCallback(
    (event: SSEEvent) => {
      if (event.type === "account.sync.updated") {
        api
          .fetchAccounts()
          .then((accs) => setAccounts(accs))
          .catch(() => {})
        setAccountViewRefreshNonce((n) => n + 1)
        void loadTags()
        if (event.portfolioId === currentPortfolio?.id) {
          void refetchAll()
          void handleRefreshAvailableFunds()
        }
        return
      }

      if (event.portfolioId !== currentPortfolio?.id) return

      switch (event.type) {
        case "sync.started":
          setSyncStatusState((prev) => ({
            portfolioId: event.portfolioId,
            status: {
              lastSyncAt: prev?.portfolioId === event.portfolioId ? prev.status.lastSyncAt : "",
              lastSyncErr: "",
              syncing: true,
            },
          }))
          break

        case "sync.completed": {
          const data = event.data as SyncCompletedData
          setSyncStatusState({
            portfolioId: event.portfolioId,
            status: {
              syncing: false,
              lastSyncAt: data.lastSyncAt,
              lastSyncErr: "",
            },
          })
          break
        }

        case "sync.failed": {
          const data = event.data as SyncFailedData
          setSyncStatusState((prev) => ({
            portfolioId: event.portfolioId,
            status: {
              lastSyncAt: prev?.portfolioId === event.portfolioId ? prev.status.lastSyncAt : "",
              lastSyncErr: data.error,
              syncing: false,
            },
          }))
          break
        }

        case "price.updated": {
          const data = event.data as PriceUpdatedData
          setHoldings((prev) => applyPriceUpdatesToHoldings(prev, data.holdings))
          break
        }

        case "snapshot.created": {
          const data = event.data as SnapshotCreatedData
          if (data?.record) {
            prependRecord(data.record)
          }
          break
        }
      }
    },
    [
      currentPortfolio?.id,
      setHoldings,
      prependRecord,
      refetchAll,
      handleRefreshAvailableFunds,
      loadTags,
    ]
  )

  useSSE({
    onEvent: handleSSEEvent,
    enabled: !!user && !!currentPortfolio,
  })

  useEffect(() => {
    api
      .fetchSetupStatus()
      .then((s) => setSetupMode(!s.configured))
      .catch(() => setSetupMode(false))
  }, [])

  useEffect(() => {
    if (setupMode === false) {
      api
        .fetchMe()
        .then((u) => {
          setUser(u)
          if (u?.id) {
            applyCachedLayout(u.id)
          }
        })
        .catch(() => setUser(null))
        .finally(() => setAuthChecked(true))
    }
  }, [setupMode, applyCachedLayout])

  const selectPortfolioFromList = useCallback(
    (ps: Portfolio[]) => {
      setPortfolios(ps)
      setCurrentPortfolio((prev) => {
        if (prev) {
          const existing = ps.find((p) => p.id === prev.id)
          if (existing) return existing
        }
        const storedId = getStoredItem(STORAGE_KEY)
        if (storedId) {
          const stored = ps.find((p) => p.id === storedId)
          if (stored) return stored
        }
        return ps[0]
      })
    },
    [setCurrentPortfolio]
  )

  const loadPortfolios = useCallback(async (): Promise<Portfolio[]> => {
    try {
      let ps = await api.fetchPortfolios()
      if (ps.length === 0) {
        const created = await api.createPortfolio("默认组合")
        ps = [created]
      }
      selectPortfolioFromList(ps)
      return ps
    } catch (e) {
      console.error("Failed to load portfolios", e)
      return []
    }
  }, [selectPortfolioFromList])

  const applyAccounts = useCallback((list: Account[]) => {
    setAccounts(list)
    setCurrentAccount((prev) => {
      if (prev) {
        return list.find((a) => a.id === prev.id) || null
      }
      const storedId = getStoredItem(ACCOUNT_STORAGE_KEY)
      if (storedId) {
        return list.find((a) => a.id === storedId) || null
      }
      return null
    })
  }, [])

  const loadAccounts = useCallback(async () => {
    try {
      const list = await api.fetchAccounts()
      applyAccounts(list)
    } catch (e) {
      console.error("Failed to load accounts", e)
    }
  }, [applyAccounts])

  useEffect(() => {
    if (!user) return
    let cancelled = false
    const fetchInitialPortfolios = async () => {
      try {
        let ps = await api.fetchPortfolios()
        if (ps.length === 0) {
          const created = await api.createPortfolio("默认组合")
          ps = [created]
        }
        if (!cancelled) selectPortfolioFromList(ps)
      } catch (e) {
        console.error("Failed to load portfolios", e)
      }
    }
    void fetchInitialPortfolios()
    return () => {
      cancelled = true
    }
  }, [user, selectPortfolioFromList])

  useEffect(() => {
    if (!user) return
    let cancelled = false
    api
      .fetchAccounts()
      .then((list) => {
        if (!cancelled) applyAccounts(list)
      })
      .catch((e) => {
        console.error("Failed to load accounts", e)
      })
    api
      .fetchTags()
      .then((list) => {
        if (!cancelled) setTags(list)
      })
      .catch((e) => {
        console.error("Failed to load tags", e)
      })
    return () => {
      cancelled = true
    }
  }, [user, applyAccounts])

  useEffect(() => {
    const targetPortfolioId = currentPortfolio?.id ?? null
    activePortfolioIdRef.current = targetPortfolioId
    const fundsSeq = ++fundsReqSeqRef.current
    if (!targetPortfolioId) return
    let cancelled = false
    api
      .fetchSettings(targetPortfolioId)
      .then((s) => {
        if (!cancelled && activePortfolioIdRef.current === targetPortfolioId) {
          setSettingsState({ portfolioId: targetPortfolioId, value: parseSettings(s) })
        }
      })
      .catch(console.error)
    api
      .fetchAvailableFunds(targetPortfolioId)
      .then((funds) => {
        if (
          !cancelled &&
          activePortfolioIdRef.current === targetPortfolioId &&
          fundsSeq === fundsReqSeqRef.current
        ) {
          setAvailableFundsState({ portfolioId: targetPortfolioId, value: funds })
        }
      })
      .catch(console.error)
    api
      .fetchFundPrincipal(targetPortfolioId)
      .then((items) => {
        if (
          !cancelled &&
          activePortfolioIdRef.current === targetPortfolioId &&
          fundsSeq === fundsReqSeqRef.current
        ) {
          setFundPrincipalState({ portfolioId: targetPortfolioId, value: items })
        }
      })
      .catch(console.error)
    api
      .fetchPortfolioTagTargets(targetPortfolioId)
      .then((items) => {
        if (!cancelled && activePortfolioIdRef.current === targetPortfolioId) {
          setTagTargetsState({ portfolioId: targetPortfolioId, value: items })
        }
      })
      .catch(console.error)
    return () => {
      cancelled = true
    }
  }, [currentPortfolio, settingsReloadNonce])

  const handleSaveSettings = useCallback(
    async (newSettings: Settings) => {
      if (!currentPortfolio) throw new Error("未选择组合")
      const targetPortfolioId = currentPortfolio.id
      try {
        await api.updateSettings(targetPortfolioId, serializeSettings(newSettings))
        if (activePortfolioIdRef.current === targetPortfolioId) {
          setSettingsState({ portfolioId: targetPortfolioId, value: newSettings })
        }
      } catch (e) {
        console.error("Failed to save settings", e)
        throw e
      }
    },
    [currentPortfolio]
  )

  const handleDataChanged = useCallback(async () => {
    const [ps] = await Promise.all([loadPortfolios(), loadAccounts(), loadTags()])
    if (currentPortfolio && ps.some((p) => p.id === currentPortfolio.id)) {
      await Promise.all([refetchAll(), handleRefreshAvailableFunds()])
      setSettingsReloadNonce((n) => n + 1)
    }
    setAccountViewRefreshNonce((n) => n + 1)
  }, [
    currentPortfolio,
    loadPortfolios,
    loadAccounts,
    loadTags,
    refetchAll,
    handleRefreshAvailableFunds,
  ])

  const handleCreateTag = useCallback(
    async (payload: { name: string; groupName?: string; color?: string; sortOrder?: number }) => {
      const created = await api.createTag(payload)
      await loadTags()
      return created
    },
    [loadTags]
  )

  const handleUpdateTag = useCallback(
    async (
      id: string,
      updates: { name?: string; groupName?: string; color?: string; sortOrder?: number }
    ) => {
      const updated = await api.updateTag(id, updates)
      await Promise.all([loadTags(), refetchHoldings()])
      return updated
    },
    [loadTags, refetchHoldings]
  )

  const handleDeleteTag = useCallback(
    async (id: string) => {
      await api.deleteTag(id)
      setHoldingsTagFilter((prev) => (prev === id ? "all" : prev))
      setTagTargetsState((prev) =>
        prev ? { ...prev, value: prev.value.filter((t) => t.tagId !== id) } : null
      )
      await Promise.all([loadTags(), refetchHoldings()])
    },
    [loadTags, refetchHoldings]
  )

  const handleSaveTagTargets = useCallback(
    async (targets: { tagId: string; targetPct: string }[]) => {
      if (!currentPortfolio) return
      const targetPortfolioId = currentPortfolio.id
      const saved = await api.savePortfolioTagTargets(targetPortfolioId, targets)
      if (activePortfolioIdRef.current === targetPortfolioId) {
        setTagTargetsState({ portfolioId: targetPortfolioId, value: saved })
      }
    },
    [currentPortfolio]
  )

  const handleSaveHoldingTags = useCallback(
    async (holdingIds: string[], tagIds: string[]) => {
      if (!currentPortfolio) return
      for (const hid of holdingIds) {
        await api.setHoldingTags(currentPortfolio.id, hid, tagIds)
      }
      await Promise.all([refetchHoldings(), loadTags()])
    },
    [currentPortfolio, refetchHoldings, loadTags]
  )

  const handleSaveAccountHoldingTags = useCallback(
    async (portfolioId: string, holdingId: string, tagIds: string[]) => {
      await api.setHoldingTags(portfolioId, holdingId, tagIds)
      await Promise.all([refetchHoldings(), loadTags()])
    },
    [refetchHoldings, loadTags]
  )

  const handleAddHolding = useCallback(
    async (holding: Omit<Holding, "id">) => {
      await addHolding(holding)
      await Promise.all([handleRefreshAvailableFunds(), loadTags()])
    },
    [addHolding, handleRefreshAvailableFunds, loadTags]
  )

  const handleUpdateHolding = useCallback(
    async (id: string, updates: Partial<Holding>) => {
      await updateHolding(id, updates)
      if (updates.hidden !== undefined) {
        await loadTags()
      }
    },
    [updateHolding, loadTags]
  )

  const handleRemoveHolding = useCallback(
    async (id: string) => {
      await removeHolding(id)
      await Promise.all([handleRefreshAvailableFunds(), loadTags()])
    },
    [removeHolding, handleRefreshAvailableFunds, loadTags]
  )

  const handleAccountViewHoldingsChange = useCallback(async () => {
    await Promise.all([refetchHoldings(), loadTags()])
  }, [refetchHoldings, loadTags])

  const handleTriggerSync = useCallback(async () => {
    if (!currentPortfolio) return
    const pid = currentPortfolio.id
    try {
      const status = await api.triggerSync(pid)
      setSyncStatusState({ portfolioId: pid, status })
    } catch (e) {
      console.error("Failed to trigger sync", e)
    }
  }, [currentPortfolio])

  const handleSyncComplete = useCallback(
    (status: { lastSyncAt: string; lastSyncErr?: string; syncing: boolean }) => {
      if (!currentPortfolio) return
      setSyncStatusState({ portfolioId: currentPortfolio.id, status })
    },
    [currentPortfolio]
  )

  const handleLogout = useCallback(async () => {
    await api.logout()
    setUser(null)
  }, [])

  const handleShowSummary = useCallback(async () => {
    setShowSummary(true)
    setSummary(null)
    setSummaryError("")
    setSummaryLoading(true)
    try {
      const s = await api.fetchSummary(settings.displayCurrency)
      setSummary(s)
    } catch (e) {
      console.error("Failed to fetch summary", e)
      setSummaryError(e instanceof Error ? e.message : "汇总数据加载失败")
    } finally {
      setSummaryLoading(false)
    }
  }, [settings.displayCurrency])

  const portfolioTagBreakdown = useMemo(
    () =>
      computePortfolioTagBreakdown(
        holdings,
        tags,
        tagTargets,
        settings.displayCurrency,
        exchangeRates,
        settings.driftThreshold
      ),
    [holdings, tags, tagTargets, settings.displayCurrency, exchangeRates, settings.driftThreshold]
  )

  const renderLoading = (label: string) => (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-3 bg-[#F4F5F7]">
      <img src="/logo.svg" alt="投资组合管理" className="h-10 w-10" />
      <div className="flex items-center gap-2 text-xs text-[#767E8F]">
        <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
        <span>{label}</span>
      </div>
    </div>
  )

  if (setupMode === null) return renderLoading("正在初始化...")
  if (setupMode) return <SetupWizard onComplete={() => window.location.reload()} />
  if (!authChecked) return renderLoading("正在验证登录状态...")
  if (!user) return <LoginPage onLogin={() => window.location.reload()} />
  if (!currentPortfolio) return renderLoading("加载投资组合中...")
  if (loading) return renderLoading("加载资产数据...")

  const totalAssetsD = Object.values(assets).reduce(
    (sum, val) => sum.plus(toDecimal(val)),
    new Decimal(0)
  )
  const total = totalAssetsD.plus(totalFundsDisplay)
  const totalAssets = totalAssetsD.toString()
  const totalFees = holdings.reduce((sum, h) => {
    const rate = h.currency === settings.displayCurrency ? "1" : exchangeRates[h.currency]
    if (!rate) return sum
    const holdingFees = (h.lots || []).reduce((ls, l) => ls.plus(toDecimal(l.fee)), new Decimal(0))
    return sum.plus(holdingFees.times(rate))
  }, new Decimal(0))

  let principal = new Decimal(0)
  for (const item of fundPrincipal) {
    const amount = toDecimal(item.amount)
    if (item.currency === settings.displayCurrency || amount.isZero()) {
      principal = principal.plus(amount)
    } else {
      const rate = exchangeRates[item.currency]
      if (rate) principal = principal.plus(amount.times(rate))
    }
  }

  const targetPcts: Record<AssetId, number> = {
    stocks: settings.targetStocks,
    bonds: settings.targetBonds,
    cash: settings.targetCash,
    commodities: settings.targetCommodities,
    crypto: settings.targetCrypto,
    real_estate: settings.targetRealEstate,
    other: settings.targetOther,
  }

  const renderCard = (cardId: PortfolioCardId) => {
    switch (cardId) {
      case "dashboard":
        return (
          <Dashboard
            assets={assets}
            total={total.toString()}
            totalAssets={totalAssets}
            principal={principal.toString()}
            totalFees={totalFees.toString()}
            colorScheme={settings.colorScheme}
            availableFunds={availableFunds}
            exchangeRates={exchangeRates}
            portfolios={portfolios}
            currentPortfolioId={currentPortfolio.id}
            onRefreshFunds={handleRefreshAvailableFunds}
            displayCurrency={settings.displayCurrency}
            targetPcts={targetPcts}
            activeAssetFilter={holdingsAssetFilter}
            onSelectAsset={(assetId) => {
              setHoldingsAssetFilter((prev) => (prev === assetId ? "all" : assetId))
              holdingsSectionRef.current?.scrollIntoView({ behavior: "smooth", block: "start" })
            }}
            holdings={holdings}
            tags={tags}
            tagTargets={tagTargets}
            driftThreshold={settings.driftThreshold}
            activeTagFilter={holdingsTagFilter}
            onSelectTag={(tagId) => {
              setHoldingsTagFilter((prev) => (prev === tagId ? "all" : tagId))
              holdingsSectionRef.current?.scrollIntoView({ behavior: "smooth", block: "start" })
            }}
            onManageTags={(initialTab = "tags") => setTagManagerState({ open: true, initialTab })}
          />
        )
      case "rebalance":
        return (
          <RebalancePanel
            assets={assets}
            total={total.toString()}
            driftThreshold={settings.driftThreshold}
            colorScheme={settings.colorScheme}
            targetPcts={targetPcts}
            displayCurrency={settings.displayCurrency}
            holdings={holdings}
            availableFundsTotal={totalFundsDisplay.toString()}
            exchangeRates={exchangeRates}
            onInspectAsset={(assetId) => {
              setHoldingsAssetFilter(assetId)
              holdingsSectionRef.current?.scrollIntoView({ behavior: "smooth", block: "start" })
            }}
          />
        )
      case "performance":
        return (
          <PerformancePanel
            portfolioId={currentPortfolio.id}
            displayCurrency={settings.displayCurrency}
            colorScheme={settings.colorScheme}
            onSaveRecord={saveRecord}
            refreshToken={analyticsRefreshToken}
            autoSnapshotLabel={formatAutoSnapshotLabel(settings)}
          />
        )
      case "holdings":
        return (
          <div ref={holdingsSectionRef} className="scroll-mt-28 lg:scroll-mt-20">
            <HoldingsManager
              portfolioId={currentPortfolio.id}
              holdings={holdings}
              setHoldings={setHoldings}
              total={total.toString()}
              onAddHolding={handleAddHolding}
              onUpdateHolding={handleUpdateHolding}
              onRemoveHolding={handleRemoveHolding}
              colorScheme={settings.colorScheme}
              displayCurrency={settings.displayCurrency}
              onRefreshAvailableFunds={handleRefreshAvailableFunds}
              onSyncComplete={handleSyncComplete}
              accounts={accounts}
              portfolios={portfolios}
              exchangeRates={exchangeRates}
              assetFilter={holdingsAssetFilter}
              onAssetFilterChange={setHoldingsAssetFilter}
              tags={tags}
              tagFilter={holdingsTagFilter}
              onTagFilterChange={setHoldingsTagFilter}
              onManageTags={(initialTab = "tags") => setTagManagerState({ open: true, initialTab })}
              onSaveHoldingTags={handleSaveHoldingTags}
              onQuickCreateTag={handleCreateTag}
            />
          </div>
        )
      case "history":
        return (
          <HistoryPanel
            history={history}
            onDeleteRecord={deleteRecord}
            colorScheme={settings.colorScheme}
            displayCurrency={settings.displayCurrency}
          />
        )
    }
  }

  return (
    <div className="flex min-h-dvh flex-col overflow-x-hidden bg-[#F4F5F7] font-sans text-[#14161A]">
      <AppHeader
        user={user}
        viewMode={viewMode}
        onChangeViewMode={(mode) => {
          setViewMode(mode)
          if (mode === "account") setEditingLayout(false)
        }}
        portfolios={portfolios}
        currentPortfolio={currentPortfolio}
        onSelectPortfolio={setCurrentPortfolio}
        onManagePortfolios={() => setShowPortfolioManager(true)}
        accounts={accounts}
        currentAccount={currentAccount}
        onSelectAccount={setCurrentAccount}
        onManageAccounts={() => setShowAccountManager(true)}
        syncStatus={syncStatus}
        onTriggerSync={() => void handleTriggerSync()}
        privacyMode={privacyMode}
        onTogglePrivacyMode={togglePrivacyMode}
        onShowSummary={() => void handleShowSummary()}
        editingLayout={editingLayout}
        onToggleEditingLayout={() => setEditingLayout((prev) => !prev)}
        settings={settings}
        onSaveSettings={handleSaveSettings}
        onDataChanged={handleDataChanged}
        onLogout={() => void handleLogout()}
      />

      <main
        id="view-panel"
        role="tabpanel"
        className="mx-auto flex w-full max-w-[1400px] grow flex-col gap-4 px-3 py-4 pb-[calc(1.5rem+env(safe-area-inset-bottom))] sm:gap-7 sm:p-8"
      >
        {viewMode === "account" ? (
          <div key="account" className="view-content-enter view-content-enter-from-right">
            <AccountView
              selectedAccount={currentAccount}
              colorScheme={settings.colorScheme}
              portfolios={portfolios}
              currentPortfolio={currentPortfolio}
              accounts={accounts}
              onAddHolding={handleAddHolding}
              onRefreshAvailableFunds={handleRefreshAvailableFunds}
              onHoldingsChange={handleAccountViewHoldingsChange}
              refreshNonce={accountViewRefreshNonce}
              displayCurrency={settings.displayCurrency}
              exchangeRates={exchangeRates}
              tags={tags}
              onSaveHoldingTags={handleSaveAccountHoldingTags}
              onQuickCreateTag={handleCreateTag}
            />
          </div>
        ) : (
          <PortfolioCardGrid
            cardLayout={cardLayout}
            editingLayout={editingLayout}
            layoutSaving={layoutSaving}
            layoutSaveError={layoutSaveError}
            draggingCardId={draggingCardId}
            dragOverCardId={dragOverCardId}
            onSetDraggingCardId={setDraggingCardId}
            onSetDragOverCardId={setDragOverCardId}
            onUpdateCardLayout={updateCardLayout}
            onResetCardLayout={resetCardLayout}
            onDoneEditing={() => setEditingLayout(false)}
            renderCard={renderCard}
          />
        )}
      </main>

      {showPortfolioManager && (
        <PortfolioManager
          portfolios={portfolios}
          onClose={() => setShowPortfolioManager(false)}
          onRefresh={async () => {
            await loadPortfolios()
          }}
        />
      )}
      {showAccountManager && (
        <AccountManager
          accounts={accounts}
          portfolios={portfolios}
          onClose={() => setShowAccountManager(false)}
          onRefresh={async () => {
            await Promise.all([
              loadAccounts(),
              refetchAll(),
              handleRefreshAvailableFunds(),
              loadTags(),
            ])
            setAccountViewRefreshNonce((n) => n + 1)
          }}
        />
      )}
      {tagManagerState.open && (
        <TagManagerModal
          tags={tags}
          initialTab={tagManagerState.initialTab}
          portfolioId={currentPortfolio.id}
          portfolioName={currentPortfolio.name}
          tagTargets={tagTargets}
          breakdown={portfolioTagBreakdown}
          onCreateTag={handleCreateTag}
          onUpdateTag={handleUpdateTag}
          onDeleteTag={handleDeleteTag}
          onSaveTargets={handleSaveTagTargets}
          onClose={() => setTagManagerState((prev) => ({ ...prev, open: false }))}
        />
      )}
      {showSummary && (
        <SummaryDashboard
          summary={summary}
          colorScheme={settings.colorScheme}
          displayCurrency={settings.displayCurrency}
          loading={summaryLoading}
          error={summaryError}
          onRetry={() => void handleShowSummary()}
          onClose={() => setShowSummary(false)}
        />
      )}
    </div>
  )
}
