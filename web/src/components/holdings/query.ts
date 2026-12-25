import Decimal from "decimal.js"
import { Account, ASSET_DEFINITIONS, AssetId, Holding, MergedHoldingAccount } from "../../types"
import { toDecimal } from "../../utils"

export type HoldingsSortField =
  | "default"
  | "value"
  | "profit"
  | "returnRate"
  | "cost"
  | "name"
  | "assetId"

export type SortDirection = "asc" | "desc"

export type PnlFilter = "all" | "profit" | "loss"

export type QueryableHolding = Holding & {
  accounts?: MergedHoldingAccount[]
  accountName?: string
}

export interface HoldingsFilterState {
  search: string
  assetId: AssetId | "all"
  currency: string
  accountId: string
  tagId: string
  pnlFilter: PnlFilter
  sortBy: HoldingsSortField
  sortDir: SortDirection
}

export const DEFAULT_HOLDINGS_FILTER: HoldingsFilterState = {
  search: "",
  assetId: "all",
  currency: "all",
  accountId: "all",
  tagId: "all",
  pnlFilter: "all",
  sortBy: "default",
  sortDir: "desc",
}

export interface HoldingComputedMetrics {
  valueNative: Decimal
  costNative: Decimal
  profitNative: Decimal
  valueDisplay: Decimal
  costDisplay: Decimal
  profitDisplay: Decimal
  returnRate: number | null
  hasDisplayRate: boolean
}

const ASSET_SORT_ORDER: Record<AssetId, number> = {
  stocks: 0,
  bonds: 1,
  cash: 2,
  commodities: 3,
  crypto: 4,
  real_estate: 5,
  other: 6,
}

export function computeHoldingMetrics(
  h: QueryableHolding,
  displayCurrency: string,
  exchangeRates: Record<string, string> = {}
): HoldingComputedMetrics {
  const valueNative = toDecimal(h.value)
  const costNative = toDecimal(h.cost)
  const profitNative = valueNative.minus(costNative)
  const currency = h.currency || "CNY"

  let rate = new Decimal(1)
  let hasDisplayRate = true
  if (currency !== displayCurrency) {
    const rawRate = exchangeRates[currency]
    if (rawRate) {
      const parsed = toDecimal(rawRate)
      if (parsed.isFinite() && parsed.gt(0)) {
        rate = parsed
      } else {
        hasDisplayRate = false
      }
    } else {
      hasDisplayRate = false
    }
  }

  const valueDisplay = valueNative.times(rate)
  const costDisplay = costNative.times(rate)
  const profitDisplay = profitNative.times(rate)

  let returnRate: number | null = null
  if (valueNative.isFinite() && costNative.isFinite()) {
    if (costNative.gt(0)) {
      returnRate = profitNative.div(costNative).toNumber()
    } else if (profitNative.gt(0)) {
      returnRate = Number.POSITIVE_INFINITY
    }
  }

  return {
    valueNative,
    costNative,
    profitNative,
    valueDisplay,
    costDisplay,
    profitDisplay,
    returnRate,
    hasDisplayRate,
  }
}

export function hasActiveHoldingsFilter(filter: HoldingsFilterState): boolean {
  return (
    filter.search.trim() !== "" ||
    filter.assetId !== "all" ||
    filter.currency !== "all" ||
    filter.accountId !== "all" ||
    filter.tagId !== "all" ||
    filter.pnlFilter !== "all"
  )
}

export function extractHoldingsFilterOptions(
  holdings: QueryableHolding[],
  accounts: Account[] = []
): {
  currencies: string[]
  accountOptions: { id: string; name: string }[]
  assetCounts: Record<AssetId, number>
  tagCounts: Record<string, number>
  untaggedCount: number
} {
  const currencySet = new Set<string>()
  const accountMap = new Map<string, string>()
  const assetCounts: Record<AssetId, number> = {
    stocks: 0,
    bonds: 0,
    cash: 0,
    commodities: 0,
    crypto: 0,
    real_estate: 0,
    other: 0,
  }
  const tagCounts: Record<string, number> = {}
  let untaggedCount = 0

  for (const acc of accounts) {
    if (acc.id) {
      accountMap.set(acc.id, acc.name || "未命名账户")
    }
  }

  for (const h of holdings) {
    currencySet.add(h.currency || "CNY")
    if (h.assetId in assetCounts) {
      assetCounts[h.assetId] += 1
    }
    const hTags = h.tags ?? []
    if (hTags.length === 0) {
      untaggedCount += 1
    } else {
      const seen = new Set<string>()
      for (const tg of hTags) {
        if (seen.has(tg.id)) continue
        seen.add(tg.id)
        tagCounts[tg.id] = (tagCounts[tg.id] ?? 0) + 1
      }
    }
    if (h.accounts && h.accounts.length > 0) {
      for (const acc of h.accounts) {
        const id = acc.accountId || ""
        if (id && !accountMap.has(id)) {
          accountMap.set(id, acc.accountName || "未分配")
        }
      }
    } else if (h.accountId && !accountMap.has(h.accountId)) {
      accountMap.set(h.accountId, h.accountName || "未分配")
    }
  }

  const currencies = Array.from(currencySet).sort((a, b) => a.localeCompare(b))
  const accountOptions = Array.from(accountMap.entries()).map(([id, name]) => ({ id, name }))

  return { currencies, accountOptions, assetCounts, tagCounts, untaggedCount }
}

export function filterAndSortHoldings<T extends QueryableHolding>(
  holdings: T[],
  filter: HoldingsFilterState,
  displayCurrency: string,
  exchangeRates: Record<string, string> = {}
): T[] {
  const tokens = filter.search.trim().toLowerCase().split(/\s+/).filter(Boolean)

  const matched: { item: T; index: number; metrics: HoldingComputedMetrics }[] = []

  for (let index = 0; index < holdings.length; index++) {
    const item = holdings[index]

    if (filter.assetId !== "all" && item.assetId !== filter.assetId) {
      continue
    }

    const currency = item.currency || "CNY"
    if (filter.currency !== "all" && currency !== filter.currency) {
      continue
    }

    if (filter.accountId !== "all") {
      const hasAcc = item.accounts?.length
        ? item.accounts.some((acc) => acc.accountId === filter.accountId)
        : item.accountId === filter.accountId
      if (!hasAcc) {
        continue
      }
    }

    if (filter.tagId && filter.tagId !== "all") {
      const hTags = item.tags ?? []
      if (filter.tagId === "__untagged__") {
        if (hTags.length > 0) continue
      } else if (!hTags.some((tg) => tg.id === filter.tagId)) {
        continue
      }
    }

    const metrics = computeHoldingMetrics(item, displayCurrency, exchangeRates)

    if (filter.pnlFilter === "profit" && !metrics.profitNative.gt(0)) {
      continue
    }
    if (filter.pnlFilter === "loss" && !metrics.profitNative.lt(0)) {
      continue
    }

    if (tokens.length > 0) {
      const haystack = [
        item.symbol,
        item.name || "手工资产",
        item.market,
        currency,
        ASSET_DEFINITIONS[item.assetId]?.name,
        item.accountName,
        ...(item.accounts?.map((acc) => acc.accountName) || []),
        ...(item.tags?.flatMap((tg) => [tg.name, tg.groupName]) || []),
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase()

      if (!tokens.every((token) => haystack.includes(token))) {
        continue
      }
    }

    matched.push({ item, index, metrics })
  }

  if (filter.sortBy === "default") {
    return matched.map((entry) => entry.item)
  }

  const sign = filter.sortDir === "asc" ? 1 : -1

  matched.sort((a, b) => {
    let cmp = 0
    switch (filter.sortBy) {
      case "value":
        cmp = a.metrics.valueDisplay.comparedTo(b.metrics.valueDisplay) * sign
        break
      case "cost":
        cmp = a.metrics.costDisplay.comparedTo(b.metrics.costDisplay) * sign
        break
      case "profit":
        cmp = a.metrics.profitDisplay.comparedTo(b.metrics.profitDisplay) * sign
        break
      case "returnRate": {
        const ra = a.metrics.returnRate
        const rb = b.metrics.returnRate
        if (ra === null && rb === null) {
          cmp = 0
        } else if (ra === null) {
          return 1
        } else if (rb === null) {
          return -1
        } else if (ra === rb) {
          cmp = a.metrics.profitDisplay.comparedTo(b.metrics.profitDisplay) * sign
        } else {
          cmp = (ra < rb ? -1 : 1) * sign
        }
        break
      }
      case "name": {
        const na = a.item.symbol || a.item.name || "手工资产"
        const nb = b.item.symbol || b.item.name || "手工资产"
        cmp = na.localeCompare(nb, "zh-CN") * sign
        break
      }
      case "assetId": {
        const oa = ASSET_SORT_ORDER[a.item.assetId] ?? 99
        const ob = ASSET_SORT_ORDER[b.item.assetId] ?? 99
        cmp = (oa - ob) * sign
        break
      }
    }
    return cmp !== 0 ? cmp : a.index - b.index
  })

  return matched.map((entry) => entry.item)
}

export function summarizeHoldings(
  holdings: QueryableHolding[],
  displayCurrency: string,
  exchangeRates: Record<string, string> = {}
): { totalDisplay: Decimal; profitDisplay: Decimal; allRatesAvailable: boolean } {
  let totalDisplay = new Decimal(0)
  let profitDisplay = new Decimal(0)
  let allRatesAvailable = true

  for (const h of holdings) {
    const metrics = computeHoldingMetrics(h, displayCurrency, exchangeRates)
    if (!metrics.hasDisplayRate) {
      allRatesAvailable = false
    }
    totalDisplay = totalDisplay.plus(metrics.valueDisplay)
    profitDisplay = profitDisplay.plus(metrics.profitDisplay)
  }

  return { totalDisplay, profitDisplay, allRatesAvailable }
}
