import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vite-plus/test"
import type { Holding } from "../types"
import * as api from "../api"
import BuyModal from "./BuyModal"

vi.mock("../api", async () => {
  const actual = await vi.importActual<typeof import("../api")>("../api")
  return {
    ...actual,
    createHolding: vi.fn(),
    fetchExchangeRate: vi.fn(),
  }
})

const showToastMock = vi.fn()
vi.mock("./toast-context", () => ({
  useToast: () => ({
    showToast: showToastMock,
  }),
}))

const baseHolding: Holding = {
  id: "holding-1",
  portfolioId: "portfolio-1",
  assetId: "stocks",
  symbol: "AAPL",
  name: "Apple",
  market: "US",
  currency: "USD",
  shares: "1",
  price: "10",
  value: "10",
  accountId: "account-1",
}

describe("BuyModal", () => {
  it("allows zero buy price for symbol-based holdings", async () => {
    vi.clearAllMocks()
    vi.mocked(api.createHolding).mockResolvedValue(baseHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={baseHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "2" } })
    fireEvent.change(inputs[1], { target: { value: "0" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        costPrice: "0",
        cost: "0",
      })
    )
  })

  it("ignores nil UUID accountId and defaults to the default account", async () => {
    vi.clearAllMocks()
    vi.mocked(api.createHolding).mockResolvedValue(baseHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={{ ...baseHolding, accountId: "00000000-0000-0000-0000-000000000000" }}
        accounts={[
          { id: "acc-1", userId: "u1", name: "Secondary", isDefault: false, createdAt: "" },
          { id: "acc-default", userId: "u1", name: "Default", isDefault: true, createdAt: "" },
        ]}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "1" } })
    fireEvent.change(inputs[1], { target: { value: "10" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        accountId: "acc-default",
      })
    )
  })

  it("aborts submission with error toast when FX conversion fails", async () => {
    vi.clearAllMocks()
    vi.mocked(api.fetchExchangeRate).mockRejectedValue(new Error("fx down"))

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={baseHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "2" } })
    fireEvent.change(inputs[1], { target: { value: "70" } })
    const currencySelect = screen.getByDisplayValue("USD")
    fireEvent.change(currencySelect, { target: { value: "CNY" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.fetchExchangeRate).toHaveBeenCalledWith("CNYUSD"))
    expect(api.createHolding).not.toHaveBeenCalled()
    expect(showToastMock).toHaveBeenCalledWith(expect.stringContaining("汇率获取失败"), "error")
  })

  it("includes costPrice on manual buy and does not throw on empty fields", async () => {
    vi.clearAllMocks()
    const manualHolding: Holding = { ...baseHolding, symbol: "", market: "", currency: "CNY" }
    vi.mocked(api.createHolding).mockResolvedValue(manualHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={manualHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    // Empty fields show toast without crashing
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))
    expect(api.createHolding).not.toHaveBeenCalled()
    expect(showToastMock).toHaveBeenCalledWith("请输入有效的单价和份额", "error")

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "5" } })
    fireEvent.change(inputs[1], { target: { value: "10" } })
    fireEvent.change(inputs[2], { target: { value: "55" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        price: "5",
        costPrice: "5",
        shares: "10",
        cost: "50",
        value: "55",
      })
    )
  })

  it("offers EUR/GBP/JPY and converts fee by FX rate across currencies", async () => {
    vi.clearAllMocks()
    vi.mocked(api.fetchExchangeRate).mockResolvedValue({ rate: "0.14" })
    vi.mocked(api.createHolding).mockResolvedValue(baseHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={baseHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    expect(screen.getByRole("option", { name: "EUR" })).toBeInTheDocument()
    expect(screen.getByRole("option", { name: "GBP" })).toBeInTheDocument()
    expect(screen.getByRole("option", { name: "JPY" })).toBeInTheDocument()

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "2" } })
    fireEvent.change(inputs[1], { target: { value: "100" } })
    fireEvent.change(inputs[2], { target: { value: "10" } })
    fireEvent.change(screen.getByDisplayValue("USD"), { target: { value: "CNY" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        costPrice: "14",
        cost: "28",
        fee: "1.4",
      })
    )
  })

  it("buys symbol-based holding by amount with FX conversion and rejects zero price", async () => {
    vi.clearAllMocks()
    vi.mocked(api.fetchExchangeRate).mockResolvedValue({ rate: "0.14" })
    vi.mocked(api.createHolding).mockResolvedValue(baseHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={baseHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "按金额" }))

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "1000" } })
    fireEvent.change(inputs[1], { target: { value: "0" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))
    expect(api.createHolding).not.toHaveBeenCalled()
    expect(showToastMock).toHaveBeenCalledWith("按金额买入时请输入大于 0 的买入单价", "error")

    fireEvent.change(inputs[1], { target: { value: "100" } })
    fireEvent.change(inputs[2], { target: { value: "10" } })
    fireEvent.change(screen.getByDisplayValue("USD"), { target: { value: "CNY" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        shares: "10",
        costPrice: "14",
        cost: "140",
        value: "100",
        fee: "1.4",
      })
    )
  })

  it("buys manual holding without shares by amount and defaults value to amount when blank", async () => {
    vi.clearAllMocks()
    const manualHolding: Holding = {
      ...baseHolding,
      symbol: "",
      market: "",
      currency: "CNY",
      shares: "0",
      value: "0",
    }
    vi.mocked(api.createHolding).mockResolvedValue(manualHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={manualHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "按金额" }))
    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "1000" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        shares: "0",
        price: "0",
        costPrice: "0",
        cost: "1000",
        value: "1000",
      })
    )
  })

  it("computes shares when buying a share-tracked manual holding by amount", async () => {
    vi.clearAllMocks()
    const manualHolding: Holding = {
      ...baseHolding,
      symbol: "",
      market: "",
      currency: "CNY",
      shares: "100",
      value: "1000",
    }
    vi.mocked(api.createHolding).mockResolvedValue(manualHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={manualHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "按金额" }))
    const inputs = screen.getAllByRole("spinbutton")
    // inputs[0]: 买入金额, inputs[1]: 买入单价 (prefilled with 1000 / 100 = 10)
    expect(inputs[1]).toHaveValue(10)
    fireEvent.change(inputs[0], { target: { value: "500" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        shares: "50",
        price: "10",
        costPrice: "10",
        cost: "500",
        value: "500",
      })
    )
  })

  it("clears untouched auto-filled holding price when switching costCurrency", () => {
    vi.clearAllMocks()
    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={baseHolding}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    const inputs = screen.getAllByRole("spinbutton")
    expect(inputs[1]).toHaveValue(10)
    fireEvent.change(screen.getByDisplayValue("USD"), { target: { value: "CNY" } })
    expect(inputs[1]).toHaveValue(null)

    fireEvent.change(screen.getByDisplayValue("CNY"), { target: { value: "USD" } })
    expect(inputs[1]).toHaveValue(10)
  })

  it("updates manual share requirement and ref price when switching target account", async () => {
    vi.clearAllMocks()
    const manualHolding: Holding = {
      ...baseHolding,
      symbol: "",
      market: "",
      currency: "CNY",
      shares: "100",
      value: "1000",
      accountId: "acc-1",
    }
    vi.mocked(api.createHolding).mockResolvedValue(manualHolding)

    render(
      <BuyModal
        portfolioId="portfolio-1"
        holding={manualHolding}
        accounts={[
          { id: "acc-1", userId: "u1", name: "Account 1", isDefault: true, createdAt: "" },
          { id: "acc-2", userId: "u1", name: "Account 2", isDefault: false, createdAt: "" },
        ]}
        onConfirm={vi.fn()}
        onClose={vi.fn()}
      />
    )

    fireEvent.click(screen.getByRole("button", { name: "按金额" }))
    // Initially on acc-1 (100 shares, value 1000 -> ref price 10)
    expect(screen.getByText(/买入单价 \(参考: 10\)/)).toBeInTheDocument()

    // Switch to acc-2 which does not hold this asset yet -> unit price input should disappear
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "acc-2" } })
    expect(screen.queryByText(/买入单价/)).not.toBeInTheDocument()

    const inputs = screen.getAllByRole("spinbutton")
    fireEvent.change(inputs[0], { target: { value: "500" } })
    fireEvent.click(screen.getByRole("button", { name: "确认买入" }))

    await waitFor(() => expect(api.createHolding).toHaveBeenCalled())
    expect(api.createHolding).toHaveBeenCalledWith(
      "portfolio-1",
      expect.objectContaining({
        accountId: "acc-2",
        shares: "0",
        price: "0",
        costPrice: "0",
        cost: "500",
        value: "500",
      })
    )
  })
})
