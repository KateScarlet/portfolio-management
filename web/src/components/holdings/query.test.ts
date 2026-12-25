import { describe, expect, it } from "vite-plus/test"
import { Account } from "../../types"
import {
  DEFAULT_HOLDINGS_FILTER,
  QueryableHolding,
  computeHoldingMetrics,
  extractHoldingsFilterOptions,
  filterAndSortHoldings,
  hasActiveHoldingsFilter,
  summarizeHoldings,
} from "./query"

const ACCOUNTS: Account[] = [
  { id: "acc-cn", userId: "u1", name: "东方财富", isDefault: true, createdAt: "" },
  { id: "acc-us", userId: "u1", name: "盈透证券", isDefault: false, createdAt: "" },
]

const HOLDINGS: QueryableHolding[] = [
  {
    id: "h-aapl",
    assetId: "stocks",
    symbol: "AAPL.US",
    name: "苹果",
    market: "US",
    currency: "USD",
    shares: "10",
    price: "200",
    value: "2000", // 14400 CNY at 7.2
    cost: "1000", // +100%
    accountId: "acc-us",
    accounts: [
      {
        holdingId: "h-aapl",
        accountId: "acc-us",
        accountName: "盈透证券",
        shares: "10",
        cost: "1000",
        value: "2000",
      },
    ],
  },
  {
    id: "h-bond",
    assetId: "bonds",
    symbol: "511010",
    name: "国债ETF",
    market: "CN",
    currency: "CNY",
    shares: "100",
    price: "100",
    value: "10000", // 10000 CNY
    cost: "10500", // -4.76%
    accountId: "acc-cn",
    accounts: [
      {
        holdingId: "h-bond",
        accountId: "acc-cn",
        accountName: "东方财富",
        shares: "100",
        cost: "10500",
        value: "10000",
      },
    ],
  },
  {
    id: "h-recouped",
    assetId: "commodities",
    symbol: "AU",
    name: "黄金份额",
    currency: "CNY",
    shares: "10",
    price: "300",
    value: "3000",
    cost: "0", // recouped -> Infinity returnRate
    accountId: "acc-cn",
    accounts: [
      {
        holdingId: "h-recouped",
        accountId: "acc-cn",
        accountName: "东方财富",
        shares: "10",
        cost: "0",
        value: "3000",
      },
    ],
  },
  {
    id: "h-empty",
    assetId: "cash",
    symbol: "",
    name: "",
    currency: "CNY",
    shares: "0",
    price: "0",
    value: "0",
    cost: "0", // null returnRate
    accountId: "acc-cn",
    accounts: [
      {
        holdingId: "h-empty",
        accountId: "acc-cn",
        accountName: "东方财富",
        shares: "0",
        cost: "0",
        value: "0",
      },
    ],
  },
]

const FX = { USD: "7.2" }

describe("holdings query engine", () => {
  it("detects active filters accurately", () => {
    expect(hasActiveHoldingsFilter(DEFAULT_HOLDINGS_FILTER)).toBe(false)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, search: "   " })).toBe(false)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, search: "aapl" })).toBe(true)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, assetId: "stocks" })).toBe(true)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, currency: "USD" })).toBe(true)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, accountId: "acc-us" })).toBe(true)
    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, pnlFilter: "loss" })).toBe(true)
  })

  it("extracts sorted currencies, account options, and asset counts", () => {
    const opts = extractHoldingsFilterOptions(HOLDINGS, ACCOUNTS)
    expect(opts.currencies).toEqual(["CNY", "USD"])
    expect(opts.accountOptions).toEqual([
      { id: "acc-cn", name: "东方财富" },
      { id: "acc-us", name: "盈透证券" },
    ])
    expect(opts.assetCounts).toEqual({
      stocks: 1,
      bonds: 1,
      cash: 1,
      commodities: 1,
      crypto: 0,
      real_estate: 0,
      other: 0,
    })
  })

  it("supports multi-token case-insensitive search across symbol, name, asset class, currency, and account", () => {
    const res1 = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, search: "aapl 盈透 usd" },
      "CNY",
      FX
    )
    expect(res1.map((h) => h.id)).toEqual(["h-aapl"])

    const res2 = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, search: "手工资产" },
      "CNY",
      FX
    )
    expect(res2.map((h) => h.id)).toEqual(["h-empty"])

    const res3 = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, search: "债券" },
      "CNY",
      FX
    )
    expect(res3.map((h) => h.id)).toEqual(["h-bond"])
  })

  it("filters by asset category, currency, account, and profit/loss", () => {
    expect(
      filterAndSortHoldings(
        HOLDINGS,
        { ...DEFAULT_HOLDINGS_FILTER, assetId: "bonds" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-bond"])

    expect(
      filterAndSortHoldings(
        HOLDINGS,
        { ...DEFAULT_HOLDINGS_FILTER, currency: "USD" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-aapl"])

    expect(
      filterAndSortHoldings(
        HOLDINGS,
        { ...DEFAULT_HOLDINGS_FILTER, accountId: "acc-us" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-aapl"])

    expect(
      filterAndSortHoldings(
        HOLDINGS,
        { ...DEFAULT_HOLDINGS_FILTER, pnlFilter: "profit" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-aapl", "h-recouped"])

    expect(
      filterAndSortHoldings(
        HOLDINGS,
        { ...DEFAULT_HOLDINGS_FILTER, pnlFilter: "loss" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-bond"])
  })

  it("sorts cross-currency holdings using FX-normalized display values", () => {
    // AAPL value=2000 USD -> 14400 CNY > 10000 CNY bond > 3000 CNY gold > 0
    const byValDesc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "value", sortDir: "desc" },
      "CNY",
      FX
    )
    expect(byValDesc.map((h) => h.id)).toEqual(["h-aapl", "h-bond", "h-recouped", "h-empty"])

    const byValAsc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "value", sortDir: "asc" },
      "CNY",
      FX
    )
    expect(byValAsc.map((h) => h.id)).toEqual(["h-empty", "h-recouped", "h-bond", "h-aapl"])

    // Profit: AAPL +1000 USD (+7200 CNY) > gold (+3000) > empty (0) > bond (-500)
    const byProfitDesc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "profit", sortDir: "desc" },
      "CNY",
      FX
    )
    expect(byProfitDesc.map((h) => h.id)).toEqual(["h-aapl", "h-recouped", "h-empty", "h-bond"])
  })

  it("always keeps null returnRate holdings last and ranks recouped holdings as Infinity", () => {
    const desc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "returnRate", sortDir: "desc" },
      "CNY",
      FX
    )
    expect(desc.map((h) => h.id)).toEqual(["h-recouped", "h-aapl", "h-bond", "h-empty"])

    const asc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "returnRate", sortDir: "asc" },
      "CNY",
      FX
    )
    expect(asc.map((h) => h.id)).toEqual(["h-bond", "h-aapl", "h-recouped", "h-empty"])
  })

  it("sorts by assetId order and preserves original order in default mode", () => {
    const byAssetAsc = filterAndSortHoldings(
      HOLDINGS,
      { ...DEFAULT_HOLDINGS_FILTER, sortBy: "assetId", sortDir: "asc" },
      "CNY",
      FX
    )
    expect(byAssetAsc.map((h) => h.assetId)).toEqual(["stocks", "bonds", "cash", "commodities"])

    const defaultOrder = filterAndSortHoldings(HOLDINGS, DEFAULT_HOLDINGS_FILTER, "CNY", FX)
    expect(defaultOrder.map((h) => h.id)).toEqual(HOLDINGS.map((h) => h.id))
  })

  it("computes summaries and reports missing FX rates accurately", () => {
    const ok = summarizeHoldings(HOLDINGS, "CNY", FX)
    expect(ok.allRatesAvailable).toBe(true)
    expect(ok.totalDisplay.toString()).toBe("27400")
    expect(ok.profitDisplay.toString()).toBe("9700")

    const missing = summarizeHoldings(HOLDINGS, "CNY", {})
    expect(missing.allRatesAvailable).toBe(false)

    const fallbackMetrics = computeHoldingMetrics(HOLDINGS[0], "CNY", {})
    expect(fallbackMetrics.hasDisplayRate).toBe(false)
    expect(fallbackMetrics.valueDisplay.toString()).toBe("2000")
  })

  it("filters and searches by custom tags and untagged holdings", () => {
    const taggedHoldings: QueryableHolding[] = [
      {
        ...HOLDINGS[0],
        tags: [
          {
            id: "t-us",
            userId: "u1",
            name: "美股",
            groupName: "地区",
            color: "#4F46E5",
            sortOrder: 0,
            createdAt: "",
          },
        ],
      },
      {
        ...HOLDINGS[1],
        tags: [
          {
            id: "t-cn",
            userId: "u1",
            name: "利率债",
            groupName: "策略",
            color: "#10B981",
            sortOrder: 0,
            createdAt: "",
          },
        ],
      },
      HOLDINGS[2],
    ]

    const opts = extractHoldingsFilterOptions(taggedHoldings, ACCOUNTS)
    expect(opts.tagCounts).toEqual({ "t-us": 1, "t-cn": 1 })
    expect(opts.untaggedCount).toBe(1)

    expect(hasActiveHoldingsFilter({ ...DEFAULT_HOLDINGS_FILTER, tagId: "t-us" })).toBe(true)
    expect(
      filterAndSortHoldings(
        taggedHoldings,
        { ...DEFAULT_HOLDINGS_FILTER, tagId: "t-us" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-aapl"])

    expect(
      filterAndSortHoldings(
        taggedHoldings,
        { ...DEFAULT_HOLDINGS_FILTER, tagId: "__untagged__" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-recouped"])

    expect(
      filterAndSortHoldings(
        taggedHoldings,
        { ...DEFAULT_HOLDINGS_FILTER, search: "策略" },
        "CNY",
        FX
      ).map((h) => h.id)
    ).toEqual(["h-bond"])
  })
})
