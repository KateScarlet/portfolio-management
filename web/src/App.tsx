import { useState, useEffect, useLayoutEffect, useCallback, useMemo, useRef } from "react"
import Decimal from "decimal.js"
import { ChartPie, Eye, EyeOff, LoaderCircle, LogOut, RefreshCw } from "lucide-react"
import { BTN_ICON } from "./components/ui/styles"
import { usePortfolio } from "./usePortfolio"
import { useExchangeRates } from "./useExchangeRates"
import { useSSE } from "./hooks/useSSE"
import {
  Account,
  AssetId,
  Settings,
  SyncStatus,
  UserInfo,
  Portfolio,
  PortfolioSummary,
  DEFAULT_SETTINGS,
  ColorScheme,
  Holding,
  AvailableFund,
  SnapshotFrequency,
} from "./types"
import type {
  SSEEvent,
  SyncCompletedData,
  SyncFailedData,
  PriceUpdatedData,
  SnapshotCreatedData,
} from "./types/events"
import * as api from "./api"
import { toDecimal } from "./utils"
import Dashboard from "./components/Dashboard"
import HoldingsManager from "./components/HoldingsManager"
import RebalancePanel from "./components/RebalancePanel"
import HistoryPanel from "./components/HistoryPanel"
import PerformancePanel from "./components/PerformancePanel"
import SettingsPanel from "./components/SettingsPanel"
import SetupWizard from "./components/SetupWizard"
import LoginPage from "./components/LoginPage"
import UserManager from "./components/UserManager"
import PortfolioSelector from "./components/PortfolioSelector"
import PortfolioManager from "./components/PortfolioManager"
import SummaryDashboard from "./components/SummaryDashboard"
import AccountView from "./components/AccountView"
import AccountSelector from "./components/AccountSelector"
import AccountManager from "./components/AccountManager"

const STORAGE_KEY = "selectedPortfolioId"
const ACCOUNT_STORAGE_KEY = "selectedAccountId"
const PRIVACY_STORAGE_KEY = "privacyMode"

function getStoredPrivacyMode(): boolean {
  try {
    return localStorage.getItem(PRIVACY_STORAGE_KEY) === "true"
  } catch {
    return false
  }
}

function getStoredViewMode(): "portfolio" | "account" {
  try {
    const value = localStorage.getItem("viewMode")
    return value === "account" || value === "portfolio" ? value : "portfolio"
  } catch {
    return "portfolio"
  }
}

function getStoredPortfolioId(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

function setStoredPortfolioId(id: string | null) {
  try {
    if (id) {
      localStorage.setItem(STORAGE_KEY, id)
    } else {
      localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    // Ignore localStorage errors
  }
}

function getStoredAccountId(): string | null {
  try {
    return localStorage.getItem(ACCOUNT_STORAGE_KEY)
  } catch {
    return null
  }
}

function setStoredAccountId(id: string | null) {
  try {
    if (id) {
      localStorage.setItem(ACCOUNT_STORAGE_KEY, id)
    } else {
      localStorage.removeItem(ACCOUNT_STORAGE_KEY)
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
  const [privacyMode, setPrivacyMode] = useState<boolean>(() => getStoredPrivacyMode())
  const [accounts, setAccounts] = useState<Account[]>([])
  const [currentAccount, setCurrentAccount] = useState<Account | null>(null)
  const [showAccountManager, setShowAccountManager] = useState(false)
  const accountsLoadedRef = useRef(false)

  useLayoutEffect(() => {
    document.documentElement.dataset.privacy = privacyMode ? "masked" : "visible"
    try {
      localStorage.setItem(PRIVACY_STORAGE_KEY, String(privacyMode))
    } catch {
      // Ignore localStorage errors
    }
  }, [privacyMode])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.altKey && !event.ctrlKey && !event.metaKey && event.code === "KeyP") {
        const target = event.target as HTMLElement | null
        if (
          target &&
          (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable)
        ) {
          return
        }
        event.preventDefault()
        setPrivacyMode((prev) => !prev)
      }
    }
    window.addEventListener("keydown", handleKeyDown)
    return () => window.removeEventListener("keydown", handleKeyDown)
  }, [])

  useEffect(() => {
    try {
      localStorage.setItem("viewMode", viewMode)
    } catch {
      // Ignore localStorage errors
    }
  }, [viewMode])

  useEffect(() => {
    if (currentAccount) {
      setStoredAccountId(currentAccount.id)
    } else if (accountsLoadedRef.current) {
      setStoredAccountId(null)
    }
  }, [currentAccount])

  // Restore selected account from localStorage when accounts load
  useEffect(() => {
    if (accounts.length > 0) {
      accountsLoadedRef.current = true
    }
  }, [accounts])

  const setCurrentPortfolio = useCallback(
    (portfolio: Portfolio | null | ((prev: Portfolio | null) => Portfolio | null)) => {
      setCurrentPortfolioState((prev) => {
        const next = typeof portfolio === "function" ? portfolio(prev) : portfolio
        setStoredPortfolioId(next?.id || null)
        return next
      })
    },
    []
  )
  const [showSummary, setShowSummary] = useState(false)
  const [summary, setSummary] = useState<PortfolioSummary | null>(null)
  const [summaryLoading, setSummaryLoading] = useState(false)
  const [summaryError, setSummaryError] = useState("")
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS)
  const [syncStatusState, setSyncStatusState] = useState<{
    portfolioId: string
    status: SyncStatus
  } | null>(null)
  const syncStatus =
    currentPortfolio && syncStatusState?.portfolioId === currentPortfolio.id
      ? syncStatusState.status
      : null
  const [availableFunds, setAvailableFunds] = useState<AvailableFund[]>([])
  const [fundPrincipal, setFundPrincipal] = useState<AvailableFund[]>([])
  const [holdingsAssetFilter, setHoldingsAssetFilter] = useState<AssetId | "all">("all")
  const [settingsReloadNonce, setSettingsReloadNonce] = useState(0)
  const holdingsSectionRef = useRef<HTMLDivElement>(null)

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
    const result: Record<AssetId, string> = {
      stocks: "0",
      bonds: "0",
      cash: "0",
      commodities: "0",
    }
    holdings.forEach((h) => {
      if (h.currency !== settings.displayCurrency && !exchangeRates[h.currency]) return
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

  const handleSSEEvent = useCallback(
    (event: SSEEvent) => {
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
          const byHoldingId = new Map<string, PriceUpdatedData["holdings"][number]>()
          const bySymbol = new Map<string, PriceUpdatedData["holdings"]>()
          for (const u of data.holdings) {
            if (u.holdingId) byHoldingId.set(u.holdingId, u)
            const bucket = bySymbol.get(u.symbol)
            if (bucket) {
              bucket.push(u)
            } else {
              bySymbol.set(u.symbol, [u])
            }
          }
          setHoldings((prev) =>
            prev.map((h) => {
              const findMatch = (holdingId?: string) => {
                if (holdingId) {
                  const byId = byHoldingId.get(holdingId)
                  if (byId) return byId
                }
                return bySymbol
                  .get(h.symbol)
                  ?.find(
                    (u) =>
                      (!u.market || u.market === h.market) &&
                      (!u.currency || u.currency === h.currency)
                  )
              }

              if (h.accounts && h.accounts.length > 0) {
                let matchedPrice: string | null = null
                const updatedAccounts = h.accounts.map((acc) => {
                  const u = findMatch(acc.holdingId)
                  if (!u) return acc
                  matchedPrice = String(u.price)
                  return {
                    ...acc,
                    value: toDecimal(acc.shares).times(toDecimal(u.price)).toString(),
                  }
                })
                if (matchedPrice === null) return h
                const mergedValue = updatedAccounts.reduce(
                  (sum, acc) => sum.plus(toDecimal(acc.value)),
                  new Decimal(0)
                )
                return {
                  ...h,
                  price: matchedPrice,
                  value: mergedValue.toString(),
                  accounts: updatedAccounts,
                }
              }

              const updated = findMatch(h.id)
              if (!updated) return h
              return {
                ...h,
                price: String(updated.price),
                value: toDecimal(h.shares).times(toDecimal(updated.price)).toString(),
              }
            })
          )
          break
        }

        case "snapshot.created": {
          const data = event.data as SnapshotCreatedData
          if (data?.record) {
            prependRecord(data.record)
          }
          break
        }

        case "account.sync.updated": {
          api
            .fetchAccounts()
            .then((accs) => setAccounts(accs))
            .catch(() => {})
          if (event.portfolioId === currentPortfolio?.id) {
            void refetchAll()
          }
          break
        }
      }
    },
    [currentPortfolio?.id, setHoldings, prependRecord, refetchAll]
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
        .then((u) => setUser(u))
        .catch(() => setUser(null))
        .finally(() => setAuthChecked(true))
    }
  }, [setupMode])

  const loadPortfolios = useCallback(async (): Promise<Portfolio[]> => {
    try {
      let ps = await api.fetchPortfolios()
      if (ps.length === 0) {
        const created = await api.createPortfolio("默认组合")
        ps = [created]
      }
      setPortfolios(ps)
      setCurrentPortfolio((prev) => {
        if (prev) {
          const existing = ps.find((p) => p.id === prev.id)
          if (existing) return existing
        }
        const storedId = getStoredPortfolioId()
        if (storedId) {
          const stored = ps.find((p) => p.id === storedId)
          if (stored) return stored
        }
        return ps[0]
      })
      return ps
    } catch (e) {
      console.error("Failed to load portfolios", e)
      return []
    }
  }, [setCurrentPortfolio])

  const applyAccounts = useCallback((list: Account[]) => {
    setAccounts(list)
    setCurrentAccount((prev) => {
      if (prev) {
        return list.find((a) => a.id === prev.id) || null
      }
      const storedId = getStoredAccountId()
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
    const fetchPortfolios = async () => {
      try {
        let ps = await api.fetchPortfolios()
        if (ps.length === 0) {
          const created = await api.createPortfolio("默认组合")
          ps = [created]
        }
        if (!cancelled) {
          setPortfolios(ps)
          setCurrentPortfolio((prev) => {
            if (prev) {
              const existing = ps.find((p) => p.id === prev.id)
              if (existing) return existing
            }
            const storedId = getStoredPortfolioId()
            if (storedId) {
              const stored = ps.find((p) => p.id === storedId)
              if (stored) return stored
            }
            return ps[0]
          })
        }
      } catch (e) {
        console.error("Failed to load portfolios", e)
      }
    }
    void fetchPortfolios()
    return () => {
      cancelled = true
    }
  }, [user, setCurrentPortfolio])

  useEffect(() => {
    if (!user) return
    let cancelled = false
    const fetchAccounts = async () => {
      try {
        const list = await api.fetchAccounts()
        if (!cancelled) applyAccounts(list)
      } catch (e) {
        console.error("Failed to load accounts", e)
      }
    }
    void fetchAccounts()
    return () => {
      cancelled = true
    }
  }, [user, applyAccounts])

  useEffect(() => {
    if (!currentPortfolio) return
    let cancelled = false
    api
      .fetchSettings(currentPortfolio.id)
      .then((s) => {
        if (cancelled) return
        const parsedFrequency: SnapshotFrequency =
          s.snapshotFrequency === "daily" ||
          s.snapshotFrequency === "weekly" ||
          s.snapshotFrequency === "monthly" ||
          s.snapshotFrequency === "off"
            ? s.snapshotFrequency
            : DEFAULT_SETTINGS.snapshotFrequency
        const parsedWeekday =
          s.snapshotWeekday != null ? Number(s.snapshotWeekday) : DEFAULT_SETTINGS.snapshotWeekday
        const parsedDayOfMonth =
          s.snapshotDayOfMonth != null
            ? Number(s.snapshotDayOfMonth)
            : DEFAULT_SETTINGS.snapshotDayOfMonth
        setSettings({
          driftThreshold:
            s.driftThreshold != null ? Number(s.driftThreshold) : DEFAULT_SETTINGS.driftThreshold,
          syncInterval:
            s.syncInterval != null ? Number(s.syncInterval) : DEFAULT_SETTINGS.syncInterval,
          colorScheme: (s.colorScheme as ColorScheme) || DEFAULT_SETTINGS.colorScheme,
          snapshotFrequency: parsedFrequency,
          snapshotTime: s.snapshotTime || DEFAULT_SETTINGS.snapshotTime,
          snapshotWeekday: Number.isFinite(parsedWeekday)
            ? parsedWeekday
            : DEFAULT_SETTINGS.snapshotWeekday,
          snapshotDayOfMonth: Number.isFinite(parsedDayOfMonth)
            ? parsedDayOfMonth
            : DEFAULT_SETTINGS.snapshotDayOfMonth,
          snapshotTimezone: s.snapshotTimezone || DEFAULT_SETTINGS.snapshotTimezone,
          snapshotSyncBefore: s.snapshotSyncBefore !== "false",
          targetStocks:
            s.targetStocks != null ? Number(s.targetStocks) : DEFAULT_SETTINGS.targetStocks,
          targetBonds: s.targetBonds != null ? Number(s.targetBonds) : DEFAULT_SETTINGS.targetBonds,
          targetCash: s.targetCash != null ? Number(s.targetCash) : DEFAULT_SETTINGS.targetCash,
          targetCommodities:
            s.targetCommodities != null
              ? Number(s.targetCommodities)
              : s.targetGold != null
                ? Number(s.targetGold)
                : DEFAULT_SETTINGS.targetCommodities,
          telegramBotToken: s.telegramBotToken || DEFAULT_SETTINGS.telegramBotToken,
          telegramChatID: s.telegramChatID || DEFAULT_SETTINGS.telegramChatID,
          telegramEnabled: s.telegramEnabled === "true",
          telegramPriceAlert: s.telegramPriceAlert !== "false",
          telegramDriftAlert: s.telegramDriftAlert !== "false",
          telegramSummary: s.telegramSummary !== "false",
          telegramPriceThreshold:
            s.telegramPriceThreshold != null
              ? Number(s.telegramPriceThreshold)
              : DEFAULT_SETTINGS.telegramPriceThreshold,
          telegramSummaryInterval:
            s.telegramSummaryInterval || DEFAULT_SETTINGS.telegramSummaryInterval,
          displayCurrency: s.displayCurrency || DEFAULT_SETTINGS.displayCurrency,
          barkDeviceKey: s.barkDeviceKey || DEFAULT_SETTINGS.barkDeviceKey,
          barkServerURL: s.barkServerURL || DEFAULT_SETTINGS.barkServerURL,
          barkEnabled: s.barkEnabled === "true",
          barkPriceAlert: s.barkPriceAlert !== "false",
          barkDriftAlert: s.barkDriftAlert !== "false",
          barkSummary: s.barkSummary !== "false",
          barkPriceThreshold:
            s.barkPriceThreshold != null
              ? Number(s.barkPriceThreshold)
              : DEFAULT_SETTINGS.barkPriceThreshold,
          barkSummaryInterval: s.barkSummaryInterval || DEFAULT_SETTINGS.barkSummaryInterval,
        })
      })
      .catch(console.error)
    api
      .fetchAvailableFunds(currentPortfolio.id)
      .then((funds) => {
        if (!cancelled) setAvailableFunds(funds)
      })
      .catch(console.error)
    api
      .fetchFundPrincipal(currentPortfolio.id)
      .then((items) => {
        if (!cancelled) setFundPrincipal(items)
      })
      .catch(console.error)
    return () => {
      cancelled = true
    }
  }, [currentPortfolio, settingsReloadNonce])

  const handleSaveSettings = useCallback(
    async (newSettings: Settings) => {
      if (!currentPortfolio) throw new Error("未选择组合")
      try {
        await api.updateSettings(currentPortfolio.id, {
          driftThreshold: String(newSettings.driftThreshold),
          syncInterval: String(newSettings.syncInterval),
          colorScheme: newSettings.colorScheme,
          snapshotFrequency: newSettings.snapshotFrequency,
          snapshotTime: newSettings.snapshotTime,
          snapshotWeekday: String(newSettings.snapshotWeekday),
          snapshotDayOfMonth: String(newSettings.snapshotDayOfMonth),
          snapshotTimezone: newSettings.snapshotTimezone,
          snapshotSyncBefore: String(newSettings.snapshotSyncBefore),
          targetStocks: String(newSettings.targetStocks),
          targetBonds: String(newSettings.targetBonds),
          targetCash: String(newSettings.targetCash),
          targetCommodities: String(newSettings.targetCommodities),
          telegramBotToken: newSettings.telegramBotToken,
          telegramChatID: newSettings.telegramChatID,
          telegramEnabled: String(newSettings.telegramEnabled),
          telegramPriceAlert: String(newSettings.telegramPriceAlert),
          telegramDriftAlert: String(newSettings.telegramDriftAlert),
          telegramSummary: String(newSettings.telegramSummary),
          telegramPriceThreshold: String(newSettings.telegramPriceThreshold),
          telegramSummaryInterval: newSettings.telegramSummaryInterval,
          displayCurrency: newSettings.displayCurrency,
          barkDeviceKey: newSettings.barkDeviceKey,
          barkServerURL: newSettings.barkServerURL,
          barkEnabled: String(newSettings.barkEnabled),
          barkPriceAlert: String(newSettings.barkPriceAlert),
          barkDriftAlert: String(newSettings.barkDriftAlert),
          barkSummary: String(newSettings.barkSummary),
          barkPriceThreshold: String(newSettings.barkPriceThreshold),
          barkSummaryInterval: newSettings.barkSummaryInterval,
        })
        setSettings(newSettings)
      } catch (e) {
        console.error("Failed to save settings", e)
        throw e
      }
    },
    [currentPortfolio]
  )

  const handleRefreshAvailableFunds = useCallback(async () => {
    if (!currentPortfolio) return
    try {
      const [funds, principalItems] = await Promise.all([
        api.fetchAvailableFunds(currentPortfolio.id),
        api.fetchFundPrincipal(currentPortfolio.id),
      ])
      setAvailableFunds(funds)
      setFundPrincipal(principalItems)
    } catch (e) {
      console.error("Failed to refresh available funds", e)
    }
  }, [currentPortfolio])

  const handleDataChanged = useCallback(async () => {
    const [ps] = await Promise.all([loadPortfolios(), loadAccounts()])
    if (currentPortfolio && ps.some((p) => p.id === currentPortfolio.id)) {
      await Promise.all([refetchAll(), handleRefreshAvailableFunds()])
      setSettingsReloadNonce((n) => n + 1)
    }
  }, [currentPortfolio, loadPortfolios, loadAccounts, refetchAll, handleRefreshAvailableFunds])

  const handleAddHolding = useCallback(
    async (holding: Omit<Holding, "id">) => {
      await addHolding(holding)
      await handleRefreshAvailableFunds()
    },
    [addHolding, handleRefreshAvailableFunds]
  )

  const handleRemoveHolding = useCallback(
    async (id: string) => {
      await removeHolding(id)
      await handleRefreshAvailableFunds()
    },
    [removeHolding, handleRefreshAvailableFunds]
  )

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

  const renderLoading = (label: string) => (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-3 bg-[#F4F5F7]">
      <img src="/logo.svg" alt="投资组合管理" className="h-10 w-10" />
      <div className="flex items-center gap-2 text-xs text-[#767E8F]">
        <LoaderCircle className="h-3.5 w-3.5 animate-spin" />
        <span>{label}</span>
      </div>
    </div>
  )

  if (setupMode === null) {
    return renderLoading("正在初始化...")
  }

  if (setupMode) {
    return <SetupWizard onComplete={() => window.location.reload()} />
  }

  if (!authChecked) {
    return renderLoading("正在验证登录状态...")
  }

  if (!user) {
    return <LoginPage onLogin={() => window.location.reload()} />
  }

  if (!currentPortfolio) {
    return renderLoading("加载投资组合中...")
  }

  if (loading) {
    return renderLoading("加载资产数据...")
  }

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

  return (
    <div className="flex min-h-dvh flex-col overflow-x-hidden bg-[#F4F5F7] font-sans text-[#14161A]">
      <header className="sticky top-0 z-20 shrink-0 border-b border-[#E6E9EF] bg-white/85 backdrop-blur-md">
        <div className="mx-auto flex w-full max-w-[1400px] flex-col gap-2.5 px-3 py-2.5 sm:px-8 lg:min-h-16 lg:flex-row lg:items-center lg:justify-between lg:gap-3">
          <div className="flex items-center justify-between gap-2 lg:contents">
            <div className="flex min-w-0 items-center gap-2.5 lg:order-1">
              <img src="/logo.svg" alt="投资组合管理" className="h-7 w-7 shrink-0" />
              <h1 className="whitespace-nowrap text-[15px] font-semibold tracking-tight text-[#14161A] sm:text-base">
                投资组合管理
              </h1>
            </div>

            <div className="flex shrink-0 items-center gap-1 sm:gap-2 lg:order-3">
              {syncStatus &&
                (syncStatus.syncing || syncStatus.lastSyncAt || syncStatus.lastSyncErr) && (
                  <button
                    type="button"
                    onClick={handleTriggerSync}
                    disabled={syncStatus.syncing}
                    className={`inline-flex h-9 w-9 items-center justify-center rounded-lg border p-0 text-[11px] font-medium transition-colors disabled:opacity-50 md:h-auto md:w-auto md:gap-1.5 md:px-2.5 md:py-1 ${
                      syncStatus.lastSyncErr
                        ? "border-red-200 bg-red-50 text-red-700 hover:bg-red-100"
                        : "border-[#E6E9EF] bg-[#FAFBFD] text-[#5A6272] hover:border-[#CFD5DF] hover:text-[#14161A]"
                    }`}
                    title={
                      syncStatus.lastSyncErr
                        ? `同步失败: ${syncStatus.lastSyncErr}`
                        : "手动同步价格"
                    }
                    aria-label={
                      syncStatus.lastSyncErr
                        ? `同步失败: ${syncStatus.lastSyncErr}`
                        : "手动同步价格"
                    }
                  >
                    {syncStatus.syncing ? (
                      <LoaderCircle className="h-3.5 w-3.5 animate-spin md:h-3 md:w-3" />
                    ) : (
                      <RefreshCw className="h-3.5 w-3.5 md:h-3 md:w-3" />
                    )}
                    <span className="hidden max-w-44 truncate md:inline">
                      {syncStatus.syncing
                        ? "同步中..."
                        : syncStatus.lastSyncErr
                          ? `同步失败: ${syncStatus.lastSyncErr}`
                          : `已同步 ${new Date(syncStatus.lastSyncAt).toLocaleTimeString()}`}
                    </span>
                  </button>
                )}
              <button
                type="button"
                onClick={() => setPrivacyMode((prev) => !prev)}
                aria-pressed={privacyMode}
                className={`${BTN_ICON} ${privacyMode ? "bg-[#EFF1F5] text-[#14161A]" : ""}`}
                title={privacyMode ? "显示金额 (Alt+P)" : "隐私模式：隐藏金额 (Alt+P)"}
                aria-label={privacyMode ? "显示金额" : "隐藏金额"}
              >
                {privacyMode ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
              </button>
              <button
                type="button"
                onClick={handleShowSummary}
                className={BTN_ICON}
                title="查看投资组合汇总"
                aria-label="查看投资组合汇总"
              >
                <ChartPie className="h-4 w-4" />
              </button>
              <SettingsPanel
                settings={settings}
                onSave={handleSaveSettings}
                userRole={user.role}
                portfolioId={currentPortfolio.id}
                onDataChanged={handleDataChanged}
              />
              {user.role === "admin" && <UserManager currentUser={user} />}
              <span className="mx-1 hidden h-5 w-px bg-[#E6E9EF] sm:block" aria-hidden="true" />
              <div className="flex items-center gap-2">
                <span className="hidden rounded-lg bg-[#F1F3F6] px-2 py-1 text-xs font-medium text-[#4B5262] sm:inline">
                  {user.username}
                </span>
                <button
                  type="button"
                  onClick={handleLogout}
                  className="inline-flex h-9 items-center gap-1 rounded-lg px-2 text-xs font-medium text-[#5A6272] transition-colors hover:bg-[#F1F3F6] hover:text-[#14161A] sm:h-8"
                  title="退出登录"
                  aria-label="退出登录"
                >
                  <LogOut className="h-3.5 w-3.5" />
                  <span className="hidden sm:inline">退出</span>
                </button>
              </div>
            </div>
          </div>

          <div className="flex w-full items-center gap-2 lg:order-2 lg:w-auto lg:flex-1 lg:pl-2">
            <div
              role="tablist"
              aria-label="资产视图"
              className="relative grid shrink-0 grid-cols-2 items-center rounded-xl bg-[#EFF1F5] p-0.5"
            >
              <span
                aria-hidden="true"
                className={`absolute inset-y-0.5 left-0.5 w-[calc(50%-2px)] rounded-[10px] bg-white shadow-xs transition-transform duration-300 ease-out motion-reduce:transition-none ${
                  viewMode === "account" ? "translate-x-full" : "translate-x-0"
                }`}
              />
              <button
                type="button"
                role="tab"
                aria-selected={viewMode === "portfolio"}
                aria-controls="view-panel"
                onClick={() => setViewMode("portfolio")}
                className={`relative z-1 whitespace-nowrap rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-colors duration-200 sm:px-3 sm:py-1 ${
                  viewMode === "portfolio"
                    ? "text-[#14161A]"
                    : "text-[#5A6272] hover:text-[#14161A]"
                }`}
              >
                组合视图
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={viewMode === "account"}
                aria-controls="view-panel"
                onClick={() => setViewMode("account")}
                className={`relative z-1 whitespace-nowrap rounded-[10px] px-2.5 py-1.5 text-xs font-medium transition-colors duration-200 sm:px-3 sm:py-1 ${
                  viewMode === "account" ? "text-[#14161A]" : "text-[#5A6272] hover:text-[#14161A]"
                }`}
              >
                账户视图
              </button>
            </div>
            <span className="hidden h-5 w-px bg-[#E6E9EF] lg:block" aria-hidden="true" />
            {viewMode === "portfolio" && (
              <PortfolioSelector
                portfolios={portfolios}
                current={currentPortfolio}
                onSelect={setCurrentPortfolio}
                onManage={() => setShowPortfolioManager(true)}
                className="flex-1 lg:flex-none"
              />
            )}
            {viewMode === "account" && (
              <AccountSelector
                accounts={accounts}
                current={currentAccount}
                onSelect={setCurrentAccount}
                onManage={() => setShowAccountManager(true)}
                className="flex-1 lg:flex-none"
              />
            )}
          </div>
        </div>
      </header>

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
              onHoldingsChange={refetchHoldings}
              displayCurrency={settings.displayCurrency}
              exchangeRates={exchangeRates}
            />
          </div>
        ) : (
          <div
            key="portfolio"
            className="view-content-enter view-content-enter-from-left flex flex-col gap-4 sm:gap-7"
          >
            <div className="grid grid-cols-1 gap-4 sm:gap-6 lg:grid-cols-12 lg:gap-8">
              <div className="flex h-full flex-col gap-4 sm:gap-6 lg:col-span-5">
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
                  activeAssetFilter={holdingsAssetFilter}
                  onSelectAsset={(assetId) => {
                    setHoldingsAssetFilter((prev) => (prev === assetId ? "all" : assetId))
                    holdingsSectionRef.current?.scrollIntoView({
                      behavior: "smooth",
                      block: "start",
                    })
                  }}
                />
              </div>
              <div className="flex h-full flex-col gap-4 sm:gap-6 lg:col-span-7">
                <RebalancePanel
                  assets={assets}
                  total={total.toString()}
                  driftThreshold={settings.driftThreshold}
                  colorScheme={settings.colorScheme}
                  targetPcts={{
                    stocks: settings.targetStocks,
                    bonds: settings.targetBonds,
                    cash: settings.targetCash,
                    commodities: settings.targetCommodities,
                  }}
                  displayCurrency={settings.displayCurrency}
                  holdings={holdings}
                  availableFundsTotal={totalFundsDisplay.toString()}
                  exchangeRates={exchangeRates}
                  onInspectAsset={(assetId) => {
                    setHoldingsAssetFilter(assetId)
                    holdingsSectionRef.current?.scrollIntoView({
                      behavior: "smooth",
                      block: "start",
                    })
                  }}
                />
              </div>
            </div>

            <div className="flex flex-col gap-4 sm:gap-6">
              <PerformancePanel
                portfolioId={currentPortfolio.id}
                displayCurrency={settings.displayCurrency}
                colorScheme={settings.colorScheme}
                onSaveRecord={saveRecord}
                refreshToken={`${history.length}:${history[0]?.id ?? ""}:${total.toString()}:${principal.toString()}`}
                autoSnapshotLabel={
                  settings.snapshotFrequency === "off"
                    ? undefined
                    : settings.snapshotFrequency === "daily"
                      ? `每日 ${settings.snapshotTime}`
                      : settings.snapshotFrequency === "weekly"
                        ? `每周${["日", "一", "二", "三", "四", "五", "六"][settings.snapshotWeekday] ?? "五"} ${settings.snapshotTime}`
                        : `每月${settings.snapshotDayOfMonth >= 31 ? "月末" : `${settings.snapshotDayOfMonth}日`} ${settings.snapshotTime}`
                }
              />
              <div ref={holdingsSectionRef} className="scroll-mt-28 lg:scroll-mt-20">
                <HoldingsManager
                  portfolioId={currentPortfolio.id}
                  holdings={holdings}
                  setHoldings={setHoldings}
                  total={total.toString()}
                  onAddHolding={handleAddHolding}
                  onUpdateHolding={updateHolding}
                  onRemoveHolding={handleRemoveHolding}
                  onSaveRecord={saveRecord}
                  colorScheme={settings.colorScheme}
                  displayCurrency={settings.displayCurrency}
                  onRefreshAvailableFunds={handleRefreshAvailableFunds}
                  onSyncComplete={handleSyncComplete}
                  accounts={accounts}
                  portfolios={portfolios}
                  exchangeRates={exchangeRates}
                  assetFilter={holdingsAssetFilter}
                  onAssetFilterChange={setHoldingsAssetFilter}
                />
              </div>
              <HistoryPanel
                history={history}
                onDeleteRecord={deleteRecord}
                colorScheme={settings.colorScheme}
                displayCurrency={settings.displayCurrency}
              />
            </div>
          </div>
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
            await loadAccounts()
            await refetchAll()
          }}
        />
      )}
      {showSummary && (
        <SummaryDashboard
          summary={summary}
          colorScheme={settings.colorScheme}
          displayCurrency={settings.displayCurrency}
          loading={summaryLoading}
          error={summaryError}
          onRetry={handleShowSummary}
          onClose={() => setShowSummary(false)}
        />
      )}
    </div>
  )
}
