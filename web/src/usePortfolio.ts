import { useState, useEffect, useCallback, useMemo } from "react"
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

export function usePortfolio(
  portfolioId: string | null,
  displayCurrency: string = "CNY",
  exchangeRates: Record<string, string> = {}
) {
  const [holdings, setHoldings] = useState<MergedHolding[]>([])
  const [history, setHistory] = useState<PortfolioRecord[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    if (!portfolioId) {
      return
    }
    const fetch = async () => {
      setLoading(true)
      try {
        const [h, r] = await Promise.all([
          api.fetchHoldings(portfolioId),
          api.fetchRecords(portfolioId),
        ])
        if (!cancelled) {
          setHoldings(h)
          setHistory(r)
        }
      } catch (e) {
        console.error(e)
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void fetch()
    return () => {
      cancelled = true
    }
  }, [portfolioId])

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
    try {
      const h = await api.fetchHoldings(portfolioId)
      setHoldings(h)
    } catch (e) {
      console.error("Failed to refetch holdings", e)
    }
  }, [portfolioId])

  const refetchAll = useCallback(async () => {
    if (!portfolioId) return
    try {
      const [h, r] = await Promise.all([
        api.fetchHoldings(portfolioId),
        api.fetchRecords(portfolioId),
      ])
      setHoldings(h)
      setHistory(r)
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
    setHistory((prev) => {
      if (prev.some((r) => r.id === record.id)) return prev
      return [record, ...prev]
    })
  }, [])

  const saveRecord = useCallback(async () => {
    if (!portfolioId) return
    try {
      const result = await api.createRecord(portfolioId, displayCurrency)
      prependRecord(result)
    } catch (e) {
      console.error("Failed to save record", e)
      throw e
    }
  }, [portfolioId, displayCurrency, prependRecord])

  const deleteRecord = useCallback(
    async (id: string) => {
      if (!portfolioId) return
      try {
        await api.deleteRecord(portfolioId, id)
        setHistory((prev) => prev.filter((r) => r.id !== id))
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
