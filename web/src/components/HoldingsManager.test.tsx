import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test"
import * as api from "../api"
import { Account, Dividend, MergedHolding } from "../types"
import HoldingsManager from "./HoldingsManager"
import { ToastContext } from "./toast-context"

vi.mock("../api", () => ({
  fetchDividends: vi.fn(),
  fetchHoldings: vi.fn(),
  triggerSync: vi.fn(),
  updateLot: vi.fn(),
  deleteLot: vi.fn(),
  deleteDividend: vi.fn(),
}))

function mockMatchMedia(matches: boolean) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    configurable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

const ACCOUNTS: Account[] = [
  {
    id: "acc-1",
    userId: "u-1",
    name: "主账户",
    isDefault: true,
    createdAt: "2026-01-01T00:00:00Z",
  },
]

const SAMPLE_HOLDINGS: MergedHolding[] = [
  {
    id: "h-1",
    assetId: "stocks",
    symbol: "510300",
    name: "沪深300ETF",
    market: "CN",
    currency: "CNY",
    shares: "1000",
    price: "4.2",
    value: "4200",
    cost: "3800",
    accountId: "acc-1",
    lots: [
      {
        id: "lot-1",
        date: "2026-03-01T00:00:00Z",
        shares: "1000",
        costPrice: "3.8",
        cost: "3800",
      },
    ],
    accounts: [
      {
        holdingId: "h-1",
        accountId: "acc-1",
        accountName: "主账户",
        shares: "1000",
        cost: "3800",
        value: "4200",
        lots: [
          {
            id: "lot-1",
            date: "2026-03-01T00:00:00Z",
            shares: "1000",
            costPrice: "3.8",
            cost: "3800",
          },
        ],
      },
    ],
  },
  {
    id: "h-2",
    assetId: "cash",
    symbol: "",
    name: "货币基金",
    currency: "CNY",
    shares: "0",
    price: "0",
    value: "5000",
    cost: "5000",
    accountId: "acc-1",
    lots: [],
    accounts: [
      {
        holdingId: "h-2",
        accountId: "acc-1",
        accountName: "主账户",
        shares: "0",
        cost: "5000",
        value: "5000",
        lots: [],
      },
    ],
  },
]

const SAMPLE_DIVIDENDS: Dividend[] = [
  {
    id: "div-1",
    userId: "u-1",
    portfolioId: "p-1",
    holdingId: "h-1",
    type: "cash",
    grossAmount: "120",
    taxAmount: "0",
    netAmount: "120",
    currency: "CNY",
    paymentDate: "2026-05-01T00:00:00Z",
    sharesAtPayment: "1000",
    reinvestmentPrice: "0",
    reinvestedShares: "0",
    fundTxId: "tx-1",
    createdAt: "2026-05-01T00:00:00Z",
    updatedAt: "2026-05-01T00:00:00Z",
  },
]

describe("HoldingsManager responsive layouts", () => {
  const showToast = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(api.fetchDividends).mockResolvedValue(SAMPLE_DIVIDENDS)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it("renders card layout without tables on mobile, expands details inline, edits manual value, and opens action dialogs", async () => {
    mockMatchMedia(false)
    const onUpdateHolding = vi.fn().mockResolvedValue(undefined)
    const { container } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={SAMPLE_HOLDINGS}
          setHoldings={vi.fn()}
          total="9200"
          onAddHolding={vi.fn()}
          onUpdateHolding={onUpdateHolding}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={ACCOUNTS}
        />
      </ToastContext.Provider>
    )

    expect(container.querySelector("table")).toBeNull()
    expect(screen.getByText("510300")).toBeInTheDocument()
    expect(screen.getByText("货币基金")).toBeInTheDocument()

    // Expand holding card inline to view lots & dividends
    fireEvent.click(screen.getByText("510300"))
    await waitFor(() => expect(screen.getByText("分红记录")).toBeInTheDocument())
    expect(screen.getByText("1 笔记录")).toBeInTheDocument()
    expect(container.querySelector("table")).toBeNull()

    // Manual valuation edit on mobile card
    fireEvent.click(screen.getByRole("button", { name: "估值" }))
    expect(screen.getByText("更新当前估值")).toBeInTheDocument()
    const valInput = screen.getByRole("spinbutton")
    fireEvent.change(valInput, { target: { value: "5250" } })
    fireEvent.click(screen.getByRole("button", { name: "保存" }))
    await waitFor(() => expect(onUpdateHolding).toHaveBeenCalledWith("h-2", { value: "5250" }))

    // Action dialogs open cleanly from mobile cards
    fireEvent.click(screen.getAllByRole("button", { name: "买入" })[0])
    expect(screen.getByRole("dialog", { name: "买入资产" })).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "取消" }))

    fireEvent.click(screen.getAllByRole("button", { name: "卖出" })[0])
    expect(screen.getByRole("dialog", { name: "卖出资产" })).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "取消" }))

    fireEvent.click(screen.getAllByRole("button", { name: "分红" })[0])
    expect(screen.getByRole("dialog", { name: "记录分红" })).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "取消" }))

    fireEvent.click(screen.getAllByRole("button", { name: "删除" })[0])
    expect(screen.getByRole("dialog", { name: "删除资产" })).toBeInTheDocument()
  })

  it("renders table layout on desktop", () => {
    mockMatchMedia(true)
    const { container } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={SAMPLE_HOLDINGS}
          setHoldings={vi.fn()}
          total="9200"
          onAddHolding={vi.fn()}
          onUpdateHolding={vi.fn()}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={ACCOUNTS}
        />
      </ToastContext.Provider>
    )

    expect(container.querySelector("table")).not.toBeNull()
    expect(screen.getByRole("columnheader", { name: "当前总市值" })).toBeInTheDocument()
  })

  it("supports search, asset pills, currency/PnL filters, empty-filter reset, and FX-normalized sorting", () => {
    mockMatchMedia(true)
    const multiCurrency: MergedHolding[] = [
      ...SAMPLE_HOLDINGS,
      {
        id: "h-usd",
        assetId: "stocks",
        symbol: "AAPL.US",
        name: "苹果",
        market: "US",
        currency: "USD",
        shares: "10",
        price: "100",
        value: "1000", // 7000 CNY at 7.0 -> highest value!
        cost: "1200", // loss
        accountId: "acc-1",
        accounts: [
          {
            holdingId: "h-usd",
            accountId: "acc-1",
            accountName: "主账户",
            shares: "10",
            cost: "1200",
            value: "1000",
          },
        ],
      },
    ]

    const { container } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={multiCurrency}
          setHoldings={vi.fn()}
          total="16200"
          onAddHolding={vi.fn()}
          onUpdateHolding={vi.fn()}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={ACCOUNTS}
          exchangeRates={{ USD: "7" }}
        />
      </ToastContext.Provider>
    )

    // Sort by market value descending via desktop header click -> AAPL.US (7000 CNY) first
    const valueHeaderBtn = screen.getByRole("button", { name: "当前总市值" })
    fireEvent.click(valueHeaderBtn)
    expect(screen.getByRole("columnheader", { name: "当前总市值" })).toHaveAttribute(
      "aria-sort",
      "descending"
    )
    const rows = Array.from(container.querySelectorAll("tbody tr"))
    expect(rows[0].textContent).toContain("AAPL.US")
    expect(rows[1].textContent).toContain("货币基金")
    expect(rows[2].textContent).toContain("510300")

    // Filter by search
    fireEvent.change(screen.getByLabelText("搜索持仓"), { target: { value: "510300" } })
    expect(screen.getByText("510300")).toBeInTheDocument()
    expect(screen.queryByText("AAPL.US")).not.toBeInTheDocument()

    // Empty-filter state + reset
    fireEvent.change(screen.getByLabelText("搜索持仓"), { target: { value: "不存在的代码" } })
    expect(screen.getByText("没有符合筛选条件的持仓")).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole("button", { name: "重置筛选" })[0])
    expect(screen.getByText("AAPL.US")).toBeInTheDocument()

    // Filter by currency and PnL
    fireEvent.change(screen.getByLabelText("筛选币种"), { target: { value: "USD" } })
    expect(screen.getByText("AAPL.US")).toBeInTheDocument()
    expect(screen.queryByText("510300")).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText("筛选盈亏"), { target: { value: "profit" } })
    expect(screen.getByText("没有符合筛选条件的持仓")).toBeInTheDocument()
  })

  it("respects controlled assetFilter and emits onAssetFilterChange", () => {
    mockMatchMedia(false)
    const onAssetFilterChange = vi.fn()
    render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={SAMPLE_HOLDINGS}
          setHoldings={vi.fn()}
          total="9200"
          onAddHolding={vi.fn()}
          onUpdateHolding={vi.fn()}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={ACCOUNTS}
          assetFilter="cash"
          onAssetFilterChange={onAssetFilterChange}
        />
      </ToastContext.Provider>
    )

    expect(screen.getByText("货币基金")).toBeInTheDocument()
    expect(screen.queryByText("510300")).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: /全部/ }))
    expect(onAssetFilterChange).toHaveBeenCalledWith("all")
  })

  it("displays tags, filters by tag, and allows editing tags on both manual and API holdings", async () => {
    mockMatchMedia(true)
    const onSaveHoldingTags = vi.fn().mockResolvedValue(undefined)
    const sampleTags = [
      {
        id: "t-us",
        userId: "u-1",
        name: "美股核心",
        groupName: "地区",
        color: "#4F46E5",
        sortOrder: 0,
        createdAt: "",
      },
      {
        id: "t-cash",
        userId: "u-1",
        name: "应急现金",
        groupName: "策略",
        color: "#10B981",
        sortOrder: 0,
        createdAt: "",
      },
    ]
    const mixedAccounts: Account[] = [
      ...ACCOUNTS,
      {
        id: "acc-api",
        userId: "u-1",
        name: "盈透 API",
        managementType: "api",
        isDefault: false,
        createdAt: "2026-01-01T00:00:00Z",
      },
    ]
    const taggedHoldings: MergedHolding[] = [
      { ...SAMPLE_HOLDINGS[0], tags: [sampleTags[0]] },
      {
        ...SAMPLE_HOLDINGS[1],
        id: "h-api",
        accountId: "acc-api",
        tags: [],
        accounts: [
          {
            holdingId: "h-api",
            accountId: "acc-api",
            accountName: "盈透 API",
            shares: "0",
            cost: "5000",
            value: "5000",
            lots: [],
          },
        ],
      },
    ]

    render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={taggedHoldings}
          setHoldings={vi.fn()}
          total="9200"
          onAddHolding={vi.fn()}
          onUpdateHolding={vi.fn()}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={mixedAccounts}
          tags={sampleTags}
          onSaveHoldingTags={onSaveHoldingTags}
        />
      </ToastContext.Provider>
    )

    expect(screen.getByText("美股核心")).toBeInTheDocument()

    // Filter to untagged -> only API holding remains
    fireEvent.change(screen.getByLabelText("筛选标签"), { target: { value: "__untagged__" } })
    expect(screen.queryByText("510300")).not.toBeInTheDocument()
    expect(screen.getByText("货币基金")).toBeInTheDocument()

    // Even API read-only holding exposes "标签" button
    fireEvent.click(screen.getByRole("button", { name: "标签" }))
    expect(screen.getByText("编辑持仓标签")).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "应急现金" }))
    fireEvent.click(screen.getByRole("button", { name: "保存标签" }))
    await waitFor(() => expect(onSaveHoldingTags).toHaveBeenCalledWith(["h-api"], ["t-cash"]))
  })

  it("opens 录入资产 as a modal dialog, supports manual entry with initial tags, and closes cleanly", async () => {
    mockMatchMedia(true)
    const onAddHolding = vi.fn().mockResolvedValue(undefined)
    const sampleTags = [
      {
        id: "t-us",
        userId: "u-1",
        name: "美股核心",
        groupName: "地区",
        color: "#4F46E5",
        sortOrder: 0,
        createdAt: "",
      },
    ]

    render(
      <ToastContext.Provider value={{ showToast }}>
        <HoldingsManager
          portfolioId="p-1"
          holdings={SAMPLE_HOLDINGS}
          setHoldings={vi.fn()}
          total="9200"
          onAddHolding={onAddHolding}
          onUpdateHolding={vi.fn()}
          onRemoveHolding={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
          onRefreshAvailableFunds={vi.fn().mockResolvedValue(undefined)}
          onSyncComplete={vi.fn()}
          accounts={ACCOUNTS}
          tags={sampleTags}
        />
      </ToastContext.Provider>
    )

    // Open modal and close via 取消
    fireEvent.click(screen.getByRole("button", { name: "录入资产" }))
    expect(screen.getByRole("dialog", { name: "录入资产" })).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "取消" }))
    expect(screen.queryByRole("dialog", { name: "录入资产" })).not.toBeInTheDocument()

    // Re-open, switch to 手动录入, fill name, select initial tag, and submit
    fireEvent.click(screen.getByRole("button", { name: "录入资产" }))
    expect(screen.getByRole("dialog", { name: "录入资产" })).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "手动录入" }))
    fireEvent.change(screen.getByLabelText("名称"), { target: { value: "实物黄金" } })
    fireEvent.click(screen.getByRole("button", { name: /美股核心/ }))
    fireEvent.click(screen.getByRole("button", { name: "确认录入" }))

    await waitFor(() =>
      expect(onAddHolding).toHaveBeenCalledWith({
        assetId: "stocks",
        symbol: "",
        name: "实物黄金",
        market: "",
        currency: "CNY",
        shares: "0",
        price: "0",
        value: "0",
        accountId: "acc-1",
        tagIds: ["t-us"],
      })
    )
    await waitFor(() =>
      expect(screen.queryByRole("dialog", { name: "录入资产" })).not.toBeInTheDocument()
    )
  })
})
