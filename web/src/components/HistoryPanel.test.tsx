import { fireEvent, render, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vite-plus/test"
import { PortfolioRecord } from "../types"
import HistoryPanel from "./HistoryPanel"
import { ToastContext } from "./toast-context"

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
})
