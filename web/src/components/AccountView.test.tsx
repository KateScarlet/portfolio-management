import { render, screen, waitFor } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vite-plus/test"
import * as api from "../api"
import { mockMatchMedia } from "../test/domHelpers"
import type { Account, HoldingWithAccount } from "../types"
import AccountView from "./AccountView"
import { ToastProvider } from "./Toast"

vi.mock("../api", () => ({
  fetchAccountViewHoldings: vi.fn(),
  updateHolding: vi.fn(),
  deleteHolding: vi.fn(),
}))

const binanceAccount: Account = {
  id: "acc-binance",
  userId: "user-1",
  name: "Binance",
  managementType: "api",
  isDefault: false,
  createdAt: "2026-01-01T00:00:00Z",
}

const zeroHolding: HoldingWithAccount = {
  id: "h-qqqm",
  assetId: "stocks",
  portfolioId: "pf-1",
  accountId: "acc-binance",
  accountName: "Binance",
  accountManagementType: "api",
  symbol: "QQQM.US",
  name: "Invesco NASDAQ 100 ETF",
  market: "US",
  currency: "USD",
  shares: "0",
  price: "280.38",
  costPrice: "0",
  value: "0",
  cost: "59.87",
  totalDividends: "0",
  date: "2026-07-15T00:00:00Z",
  lots: [],
}

describe("AccountView zero-value display", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(api.fetchAccountViewHoldings).mockResolvedValue([zeroHolding])
  })

  it("hides zero dividends and renders '-' instead of '$0.0000 × 0' on desktop", async () => {
    mockMatchMedia(false)
    render(
      <ToastProvider>
        <AccountView
          selectedAccount={binanceAccount}
          colorScheme="green-up"
          portfolios={[]}
          currentPortfolio={null}
          accounts={[binanceAccount]}
          onAddHolding={vi.fn()}
          onRefreshAvailableFunds={vi.fn()}
        />
      </ToastProvider>
    )

    await waitFor(() => expect(screen.getByText("QQQM.US")).toBeInTheDocument())
    expect(screen.queryByText(/累计分红/)).not.toBeInTheDocument()
    expect(screen.queryByText(/× 0/)).not.toBeInTheDocument()
    expect(screen.queryByText(/\$0\.0000/)).not.toBeInTheDocument()
    expect(screen.getByText("$-59.87")).toBeInTheDocument()
  })

  it("hides zero dividends and zero shares on mobile cards", async () => {
    mockMatchMedia(true)
    render(
      <ToastProvider>
        <AccountView
          selectedAccount={binanceAccount}
          colorScheme="green-up"
          portfolios={[]}
          currentPortfolio={null}
          accounts={[binanceAccount]}
          onAddHolding={vi.fn()}
          onRefreshAvailableFunds={vi.fn()}
        />
      </ToastProvider>
    )

    await waitFor(() => expect(screen.getByText("QQQM.US")).toBeInTheDocument())
    expect(screen.queryByText(/累计分红/)).not.toBeInTheDocument()
    expect(screen.queryByText(/× 0/)).not.toBeInTheDocument()
    expect(screen.queryByText(/\$0\.0000/)).not.toBeInTheDocument()
  })
})
