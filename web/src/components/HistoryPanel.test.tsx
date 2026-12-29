import { fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vite-plus/test"
import { mockMatchMedia } from "../test/domHelpers"
import { PortfolioRecord } from "../types"
import HistoryPanel from "./HistoryPanel"
import { ToastContext } from "./toast-context"

const SAMPLE_HISTORY: PortfolioRecord[] = [
  {
    id: "rec-1",
    timestamp: "2026-06-15T10:30:00Z",
    total: "120000",
    principal: "100000",
    currency: "CNY",
    assets: {
      stocks: "70000",
      bonds: "30000",
      cash: "10000",
      commodities: "10000",
    },
    holdings: [
      {
        assetId: "stocks",
        symbol: "510300",
        name: "沪深300ETF",
        currency: "CNY",
        shares: "1000",
        price: "70",
        costPrice: "50",
        value: "70000",
        cost: "50000",
      },
    ],
  },
]

describe("HistoryPanel responsive layouts", () => {
  const showToast = vi.fn()

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it("renders card layout without tables on mobile and expands snapshot holdings inline", () => {
    mockMatchMedia(false)
    const onDeleteRecord = vi.fn()
    const { container } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={SAMPLE_HISTORY}
          onDeleteRecord={onDeleteRecord}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(container.querySelector("table")).toBeNull()
    expect(screen.getByText("历史快照与盈亏记录")).toBeInTheDocument()
    expect(screen.getByText("股票")).toBeInTheDocument()
    expect(screen.queryByText("510300")).not.toBeInTheDocument()

    fireEvent.click(screen.getByText("¥120,000.00"))
    expect(screen.getByText("持仓明细")).toBeInTheDocument()
    expect(screen.getByText("510300")).toBeInTheDocument()
    expect(screen.getByText("沪深300ETF")).toBeInTheDocument()
    expect(container.querySelector("table")).toBeNull()
  })

  it("renders table layout on desktop", () => {
    mockMatchMedia(true)
    const { container } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={SAMPLE_HISTORY}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(container.querySelector("table")).not.toBeNull()
    expect(screen.getByRole("columnheader", { name: "累计盈亏" })).toBeInTheDocument()
  })

  it("shows the auto badge only for auto snapshots on desktop and mobile", () => {
    const historyWithAuto: PortfolioRecord[] = [
      { ...SAMPLE_HISTORY[0], id: "rec-auto", source: "auto" },
      { ...SAMPLE_HISTORY[0], id: "rec-manual", source: "manual" },
    ]

    mockMatchMedia(false)
    const { rerender } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={historyWithAuto}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )
    expect(screen.getAllByText("自动")).toHaveLength(1)

    mockMatchMedia(true)
    rerender(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={historyWithAuto}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )
    expect(screen.getAllByText("自动")).toHaveLength(1)
  })

  it("shows new asset class columns dynamically when present in snapshot history", () => {
    const extendedHistory: PortfolioRecord[] = [
      {
        ...SAMPLE_HISTORY[0],
        assets: {
          ...SAMPLE_HISTORY[0].assets,
          crypto: "2000",
          real_estate: "3000",
        },
      },
    ]

    mockMatchMedia(true)
    const { rerender } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={extendedHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )
    expect(screen.getByRole("columnheader", { name: "加密货币" })).toBeInTheDocument()
    expect(screen.getByRole("columnheader", { name: "房地产/REITs" })).toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "其他" })).not.toBeInTheDocument()

    mockMatchMedia(false)
    rerender(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={extendedHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )
    expect(screen.getByText("加密货币")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()
  })

  it("hides zero-allocation asset classes including core assets on desktop and mobile", () => {
    const partialHistory: PortfolioRecord[] = [
      {
        ...SAMPLE_HISTORY[0],
        id: "rec-partial-1",
        total: "50000",
        assets: {
          stocks: "40000",
          bonds: "0",
          cash: "0",
          commodities: "0",
          crypto: "10000",
          real_estate: "0",
          other: "0",
        },
      },
    ]

    mockMatchMedia(true)
    const { rerender } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={partialHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(screen.getByRole("columnheader", { name: "股票" })).toBeInTheDocument()
    expect(screen.getByRole("columnheader", { name: "加密货币" })).toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "债券" })).not.toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "现金" })).not.toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "商品" })).not.toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "房地产/REITs" })).not.toBeInTheDocument()
    expect(screen.queryByRole("columnheader", { name: "其他" })).not.toBeInTheDocument()

    mockMatchMedia(false)
    rerender(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={partialHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(screen.getByText("股票")).toBeInTheDocument()
    expect(screen.getByText("加密货币")).toBeInTheDocument()
    expect(screen.queryByText("债券")).not.toBeInTheDocument()
    expect(screen.queryByText("现金")).not.toBeInTheDocument()
    expect(screen.queryByText("商品")).not.toBeInTheDocument()
  })

  it("omits all asset columns and mobile asset grid when all visible snapshots have zero asset values", () => {
    const emptyAssetsHistory: PortfolioRecord[] = [
      {
        ...SAMPLE_HISTORY[0],
        id: "rec-zero",
        total: "0",
        principal: "0",
        assets: {
          stocks: "0",
          bonds: "0",
          cash: "0",
          commodities: "0",
        },
        holdings: [],
      },
    ]

    mockMatchMedia(true)
    const { container, rerender } = render(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={emptyAssetsHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(screen.getAllByRole("columnheader")).toHaveLength(5)
    expect(screen.queryByRole("columnheader", { name: "股票" })).not.toBeInTheDocument()

    mockMatchMedia(false)
    rerender(
      <ToastContext.Provider value={{ showToast }}>
        <HistoryPanel
          history={emptyAssetsHistory}
          onDeleteRecord={vi.fn()}
          colorScheme="green-up"
          displayCurrency="CNY"
        />
      </ToastContext.Provider>
    )

    expect(container.querySelector(".grid-cols-2")).toBeNull()
  })
})
