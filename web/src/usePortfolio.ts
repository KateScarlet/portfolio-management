import {
  useState,
  useEffect,
  useCallback,
  useMemo,
  useRef,
  type Dispatch,
  type SetStateAction,
} from "react"
import Decimal from "decimal.js"
import {
  ASSET_ORDER,
  AssetId,
  Holding,
  MergedHolding,
  PortfolioRecord,
  createZeroAssetRecord,
} from "./types"
import * as api from "./api"
import { toDecimal } from "./utils"

interface PortfolioDataState {
  portfolioId: string | null
  holdings: MergedHolding[]
  history: PortfolioRecord[]
}

export function usePortfolio(
  portfolioId: string | null,
  displayCurrency: string = "CNY",
  exchangeRates: Record<string, string> = {}
) {
  const [state, setState] = useState<PortfolioDataState>({
    portfolioId: null,
    holdings: [],
    history: [],
  })
  const [loadedPortfolioId, setLoadedPortfolioId] = useState<string | null>(null)
  const activePortfolioIdRef = useRef<string | null>(portfolioId)
  const holdingsReqSeqRef = useRef(0)
  const historyReqSeqRef = useRef(0)

  useEffect(() => {
    activePortfolioIdRef.current = portfolioId
    const hSeq = ++holdingsReqSeqRef.current
    const rSeq = ++historyReqSeqRef.current
    let cancelled = false
    if (!portfolioId) {
      return
    }
    const fetch = async () => {
      try {
        const [h, r] = await Promise.all([
          api.fetchHoldings(portfolioId),
          api.fetchRecords(portfolioId),
        ])
        if (cancelled || activePortfolioIdRef.current !== portfolioId) return
        setState((prev) => ({
          portfolioId,
          holdings:
            hSeq === holdingsReqSeqRef.current
              ? h
              : prev.portfolioId === portfolioId
                ? prev.holdings
                : [],
          history:
            rSeq === historyReqSeqRef.current
              ? r
              : prev.portfolioId === portfolioId
                ? prev.history
                : [],
        }))
      } catch (e) {
        console.error(e)
      } finally {
        if (!cancelled && activePortfolioIdRef.current === portfolioId) {
          setLoadedPortfolioId(portfolioId)
        }
      }
    }
    void fetch()
    return () => {
      cancelled = true
    }
  }, [portfolioId])

  const holdings = useMemo(
    () => (state.portfolioId === portfolioId ? state.holdings : []),
    [state.portfolioId, state.holdings, portfolioId]
  )
  const history = useMemo(
    () => (state.portfolioId === portfolioId ? state.history : []),
    [state.portfolioId, state.history, portfolioId]
  )
  const loading = Boolean(portfolioId) && loadedPortfolioId !== portfolioId

  const setHoldings = useCallback<Dispatch<SetStateAction<MergedHolding[]>>>((updater) => {
    const targetPortfolioId = activePortfolioIdRef.current
    if (!targetPortfolioId) return
    setState((prev) => {
      const currentHoldings = prev.portfolioId === targetPortfolioId ? prev.holdings : []
      const nextHoldings = typeof updater === "function" ? updater(currentHoldings) : updater
      return {
        portfolioId: targetPortfolioId,
        holdings: nextHoldings,
        history: prev.portfolioId === targetPortfolioId ? prev.history : [],
      }
    })
  }, [])

  const assets = useMemo<Record<AssetId, string>>(() => {
    const totals = {} as Record<AssetId, Decimal>
    for (const id of ASSET_ORDER) {
      totals[id] = new Decimal(0)
    }
    for (const h of holdings) {
      if (h.currency !== displayCurrency && !exchangeRates[h.currency]) continue
      if (!(h.assetId in totals)) continue
      const rate = h.currency === displayCurrency ? "1" : exchangeRates[h.currency]
      totals[h.assetId] = totals[h.assetId].plus(toDecimal(h.value).times(rate))
    }
    const result = createZeroAssetRecord()
    for (const id of ASSET_ORDER) {
      result[id] = totals[id].toString()
    }
    return result
  }, [holdings, displayCurrency, exchangeRates])

  const refetchHoldings = useCallback(async () => {
    if (!portfolioId) return
    const hSeq = ++holdingsReqSeqRef.current
    try {
      const h = await api.fetchHoldings(portfolioId)
      if (activePortfolioIdRef.current !== portfolioId || hSeq !== holdingsReqSeqRef.current) return
      setState((prev) => ({
        portfolioId,
        holdings: h,
        history: prev.portfolioId === portfolioId ? prev.history : [],
      }))
    } catch (e) {
      console.error("Failed to refetch holdings", e)
    }
  }, [portfolioId])

  const refetchAll = useCallback(async () => {
    if (!portfolioId) return
    const hSeq = ++holdingsReqSeqRef.current
    const rSeq = ++historyReqSeqRef.current
    try {
      const [h, r] = await Promise.all([
        api.fetchHoldings(portfolioId),
        api.fetchRecords(portfolioId),
      ])
      if (activePortfolioIdRef.current !== portfolioId) return
      setState((prev) => ({
        portfolioId,
        holdings:
          hSeq === holdingsReqSeqRef.current
            ? h
            : prev.portfolioId === portfolioId
              ? prev.holdings
              : [],
        history:
          rSeq === historyReqSeqRef.current
            ? r
            : prev.portfolioId === portfolioId
              ? prev.history
              : [],
      }))
    } catch (e) {
      console.error("Failed to refetch portfolio data", e)
    }
  }, [portfolioId])

  const addHolding = useCallback(
    async (holding: Omit<Holding, "id">) => {
      if (!portfolioId) return
      await api.createHolding(portfolioId, holding)
      await refetchHoldings()
    },
    [portfolioId, refetchHoldings]
  )

  const updateHolding = useCallback(
    async (id: string, updates: Partial<Holding>) => {
      if (!portfolioId) return
      try {
        await api.updateHolding(portfolioId, id, updates)
        await refetchHoldings()
      } catch (e) {
        console.error("Failed to update holding", e)
        throw e
      }
    },
    [portfolioId, refetchHoldings]
  )

  const removeHolding = useCallback(
    async (id: string) => {
      if (!portfolioId) return
      try {
        await api.deleteHolding(portfolioId, id)
        await refetchHoldings()
      } catch (e) {
        console.error("Failed to remove holding", e)
        throw e
      }
    },
    [portfolioId, refetchHoldings]
  )

  const prependRecord = useCallback((record: PortfolioRecord) => {
    const targetPortfolioId = activePortfolioIdRef.current
    if (!targetPortfolioId) return
    setState((prev) => {
      const currentHistory = prev.portfolioId === targetPortfolioId ? prev.history : []
      if (currentHistory.some((r) => r.id === record.id)) return prev
      return {
        portfolioId: targetPortfolioId,
        holdings: prev.portfolioId === targetPortfolioId ? prev.holdings : [],
        history: [record, ...currentHistory],
      }
    })
  }, [])

  const saveRecord = useCallback(async () => {
    if (!portfolioId) return
    try {
      const result = await api.createRecord(portfolioId, displayCurrency)
      if (activePortfolioIdRef.current !== portfolioId) return
      setState((prev) => {
        const currentHistory = prev.portfolioId === portfolioId ? prev.history : []
        if (currentHistory.some((r) => r.id === result.id)) return prev
        return {
          portfolioId,
          holdings: prev.portfolioId === portfolioId ? prev.holdings : [],
          history: [result, ...currentHistory],
        }
      })
    } catch (e) {
      console.error("Failed to save record", e)
      throw e
    }
  }, [portfolioId, displayCurrency])

  const deleteRecord = useCallback(
    async (id: string) => {
      if (!portfolioId) return
      try {
        await api.deleteRecord(portfolioId, id)
        if (activePortfolioIdRef.current !== portfolioId) return
        setState((prev) => {
          if (prev.portfolioId !== portfolioId) return prev
          return { ...prev, history: prev.history.filter((r) => r.id !== id) }
        })
      } catch (e) {
        console.error("Failed to delete record", e)
        throw e
      }
    },
    [portfolioId]
  )

  return {
    holdings,
    setHoldings,
    refetchHoldings,
    refetchAll,
    assets,
    history,
    loading,
    addHolding,
    updateHolding,
    removeHolding,
    saveRecord,
    prependRecord,
    deleteRecord,
  }
}
