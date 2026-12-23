import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vite-plus/test"
import type { Holding, MergedHolding } from "../types"
import * as api from "../api"
import SellModal from "./SellModal"

vi.mock("../api", async () => {
  const actual = await vi.importActual<typeof import("../api")>("../api")
  return {
    ...actual,
    sellHolding: vi.fn(),
  }
})

vi.mock("./toast-context", () => ({
  useToast: () => ({
    showToast: vi.fn(),
  }),
}))

const tinyHolding: Holding = {
  id: "holding-1",
  portfolioId: "portfolio-1",
  assetId: "stocks",
  symbol: "BTC",
  name: "Bitcoin",
  market: "CRYPTO",
  currency: "USD",
  shares: "0.00000001",
  price: "100000",
  value: "0.001",
  cost: "0.001",
  accountId: "account-1",
}

describe("SellModal", () => {
  it("submits tiny share strings without number coercion", async () => {
    vi.mocked(api.sellHolding).mockResolvedValue({
      soldHolding: tinyHolding,
      availableFunds: "0.001",
    })

    render(
      <SellModal
        portfolioId="portfolio-1"
        holding={tinyHolding}
        displayCurrency="USD"
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "0.00000001" } })
    fireEvent.change(inputs[1], { target: { value: "100000" } })
    fireEvent.click(screen.getByRole("button", { name: "确认卖出" }))

    await waitFor(() => expect(api.sellHolding).toHaveBeenCalled())
    expect(api.sellHolding).toHaveBeenCalledWith(
      "portfolio-1",
      "holding-1",
      "0.00000001",
      "100000",
      "0",
      "0",
      expect.any(String)
    )
  })

  it("initializes multi-account merged holding to first account instead of nil UUID", async () => {
    const mergedHolding: MergedHolding = {
      id: "holding-a",
      portfolioId: "portfolio-1",
      assetId: "stocks",
      symbol: "AAPL.US",
      name: "Apple",
      market: "US",
      currency: "USD",
      shares: "30",
      price: "150",
      value: "4500",
      cost: "3000",
      accountId: "00000000-0000-0000-0000-000000000000",
      accounts: [
        {
          holdingId: "holding-a",
          accountId: "account-a",
          accountName: "Broker A",
          shares: "10",
          cost: "1000",
          value: "1500",
        },
        {
          holdingId: "holding-b",
          accountId: "account-b",
          accountName: "Broker B",
          shares: "20",
          cost: "2000",
          value: "3000",
        },
      ],
    }
    vi.mocked(api.sellHolding).mockResolvedValue({
      soldHolding: mergedHolding,
      availableFunds: "1500",
    })

    render(
      <SellModal
        portfolioId="portfolio-1"
        holding={mergedHolding}
        displayCurrency="CNY"
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText("卖出份额 (最多: 10)")).toBeInTheDocument()
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "account-b" } })
    expect(screen.getByText("卖出份额 (最多: 20)")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "确认卖出" }))
    await waitFor(() => expect(api.sellHolding).toHaveBeenCalled())
    expect(api.sellHolding).toHaveBeenCalledWith(
      "portfolio-1",
      "holding-b",
      "20",
      "150",
      "0",
      "0",
      expect.any(String)
    )
  })

  it("sells manual holding by value even when shares > 0 and rejects invalid fee or zero price", async () => {
    vi.clearAllMocks()
    const manualHolding: Holding = {
      id: "holding-manual",
      portfolioId: "portfolio-1",
      assetId: "cash",
      symbol: "",
      name: "Manual Fund",
      market: "",
      currency: "CNY",
      shares: "10",
      price: "0",
      value: "1000",
      cost: "1000",
      accountId: "account-1",
    }
    vi.mocked(api.sellHolding).mockResolvedValue({
      soldHolding: manualHolding,
      availableFunds: "490",
    })

    render(
      <SellModal
        portfolioId="portfolio-1"
        holding={manualHolding}
        displayCurrency="CNY"
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText(/卖出金额/)).toBeInTheDocument()
    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "500" } })
    fireEvent.change(inputs[1], { target: { value: "500" } })
    fireEvent.click(screen.getByRole("button", { name: "确认卖出" }))
    expect(api.sellHolding).not.toHaveBeenCalled()

    fireEvent.change(inputs[1], { target: { value: "10" } })
    fireEvent.click(screen.getByRole("button", { name: "确认卖出" }))
    await waitFor(() => expect(api.sellHolding).toHaveBeenCalled())
    expect(api.sellHolding).toHaveBeenCalledWith(
      "portfolio-1",
      "holding-manual",
      "0",
      "0",
      "10",
      "500",
      expect.any(String)
    )
  })

  it("rejects zero sell price for share-based holding", () => {
    vi.clearAllMocks()
    render(
      <SellModal
        portfolioId="portfolio-1"
        holding={tinyHolding}
        displayCurrency="USD"
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "0.00000001" } })
    fireEvent.change(inputs[1], { target: { value: "0" } })
    fireEvent.click(screen.getByRole("button", { name: "确认卖出" }))
    expect(api.sellHolding).not.toHaveBeenCalled()
  })
})
