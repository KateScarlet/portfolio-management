import { describe, it, expect, vi, beforeEach } from "vite-plus/test"
import { renderHook, waitFor } from "@testing-library/react"
import { useExchangeRates } from "./useExchangeRates"
import * as api from "./api"
import type { AvailableFund } from "./types"

const showToast = vi.fn()

vi.mock("./components/toast-context", () => ({
  useToast: () => ({ showToast }),
}))

vi.mock("./api", () => ({
  fetchExchangeRate: vi.fn(),
}))

const mockFetchExchangeRate = vi.mocked(api.fetchExchangeRate)

describe("useExchangeRates", () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it("drops previous displayCurrency rates immediately on the render where displayCurrency changes", async () => {
    mockFetchExchangeRate.mockImplementation(async (pair: string) => {
      switch (pair) {
        case "USDCNY":
          return { rate: "7.2" }
        case "HKDCNY":
          return { rate: "0.92" }
        case "CNYUSD":
          return new Promise((resolve) => {
            setTimeout(() => resolve({ rate: "0.14" }), 50)
          })
        case "HKDUSD":
          return new Promise((resolve) => {
            setTimeout(() => resolve({ rate: "0.13" }), 50)
          })
        default:
          throw new Error(`unexpected pair ${pair}`)
      }
    })

    const funds: AvailableFund[] = [{ currency: "CNY", amount: "1000" }]
    const currencies = ["CNY", "USD", "HKD"]

    const snapshots: Array<{ displayCurrency: string; rates: Record<string, string> }> = []

    const { result, rerender } = renderHook(
      ({ displayCurrency }) => {
        const rates = useExchangeRates(funds, currencies, displayCurrency)
        snapshots.push({ displayCurrency, rates })
        return rates
      },
      { initialProps: { displayCurrency: "CNY" } }
    )

    await waitFor(() => {
      expect(result.current).toEqual({ CNY: "1", USD: "7.2", HKD: "0.92" })
    })

    rerender({ displayCurrency: "USD" })

    const firstUsdRender = snapshots.find((s) => s.displayCurrency === "USD")
    expect(firstUsdRender?.rates).toEqual({ USD: "1" })
    expect(firstUsdRender?.rates.CNY).toBeUndefined()
    expect(firstUsdRender?.rates.HKD).toBeUndefined()

    await waitFor(() => {
      expect(result.current).toEqual({ USD: "1", CNY: "0.14", HKD: "0.13" })
    })
  })
})
