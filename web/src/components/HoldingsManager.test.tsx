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
          onSaveRecord={vi.fn()}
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
          onSaveRecord={vi.fn()}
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
})
