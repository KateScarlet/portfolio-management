import { describe, it, expect, vi, beforeEach } from "vite-plus/test"
import { render, screen, fireEvent, waitFor } from "@testing-library/react"
import AddHoldingForm from "./AddHoldingForm"
import * as api from "../api"
import type { Account } from "../types"

const showToast = vi.fn()

vi.mock("./toast-context", () => ({
  useToast: () => ({ showToast }),
}))

vi.mock("../api", () => ({
  fetchPrice: vi.fn(),
}))

const mockFetchPrice = vi.mocked(api.fetchPrice)

const DEFAULT_ACCOUNT: Account = {
  id: "acc-1",
  userId: "user-1",
  name: "默认账户",
  description: "",
  broker: "",
  managementType: "manual",
  isDefault: true,
  createdAt: "2026-01-01T00:00:00Z",
}

describe("AddHoldingForm quote currency handling", () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it("uses normalized data.currency returned by quote API instead of hardcoding market currency", async () => {
    mockFetchPrice.mockResolvedValue({
      symbol: "7203.T",
      name: "Toyota Motor",
      price: 2800,
      originalPrice: 2800,
      currency: " jpy ",
      originalCurrency: "JPY",
      unit: "",
    })

    const onAddHolding = vi.fn().mockResolvedValue(undefined)
    const onClose = vi.fn()

    render(
      <AddHoldingForm
        onAddHolding={onAddHolding}
        onClose={onClose}
        accounts={[DEFAULT_ACCOUNT]}
        accountId={DEFAULT_ACCOUNT.id}
      />
    )

    fireEvent.change(screen.getByLabelText("代码"), { target: { value: "7203.T" } })
    fireEvent.click(screen.getByRole("button", { name: "确认录入" }))

    await waitFor(() => {
      expect(onAddHolding).toHaveBeenCalledTimes(1)
    })
    expect(onAddHolding).toHaveBeenCalledWith(
      expect.objectContaining({
        symbol: "7203.T",
        market: "US",
        currency: "JPY",
        price: "2800",
      })
    )
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it("falls back to market default currency when quote API returns empty currency", async () => {
    mockFetchPrice.mockResolvedValue({
      symbol: "0700.HK",
      name: "腾讯控股",
      price: 400,
      originalPrice: 400,
      currency: "   ",
      originalCurrency: "",
      unit: "",
    })

    const onAddHolding = vi.fn().mockResolvedValue(undefined)
    render(
      <AddHoldingForm
        onAddHolding={onAddHolding}
        onClose={vi.fn()}
        accounts={[DEFAULT_ACCOUNT]}
        accountId={DEFAULT_ACCOUNT.id}
      />
    )

    fireEvent.change(screen.getByLabelText("市场"), { target: { value: "HK" } })
    fireEvent.change(screen.getByLabelText("代码"), {
      target: { value: "0700.HK" },
    })
    fireEvent.click(screen.getByRole("button", { name: "确认录入" }))

    await waitFor(() => {
      expect(onAddHolding).toHaveBeenCalledTimes(1)
    })
    expect(onAddHolding).toHaveBeenCalledWith(
      expect.objectContaining({
        symbol: "0700.HK",
        market: "HK",
        currency: "HKD",
      })
    )
  })
})
