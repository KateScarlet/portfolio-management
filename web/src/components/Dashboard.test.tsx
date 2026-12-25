import { render, screen } from "@testing-library/react"
import type { ReactNode } from "react"
import { describe, expect, it, vi } from "vite-plus/test"
import type { Portfolio } from "../types"
import Dashboard from "./Dashboard"

vi.mock("recharts", async () => {
  const actual = await vi.importActual<typeof import("recharts")>("recharts")
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: ReactNode }) => (
      <div style={{ width: 320, height: 240 }}>{children}</div>
    ),
  }
})

const portfolio: Portfolio = {
  id: "p1",
  userId: "u1",
  name: "主组合",
  isDefault: true,
  createdAt: "2026-01-01T00:00:00Z",
}

function renderDashboard(overrides: Partial<Parameters<typeof Dashboard>[0]> = {}) {
  return render(
    <Dashboard
      assets={{
        stocks: "0",
        bonds: "0",
        cash: "0",
        commodities: "0",
        crypto: "0",
        real_estate: "0",
        other: "0",
      }}
      total="100"
      totalAssets="0"
      principal="100"
      totalFees="0"
      colorScheme="green-up"
      availableFunds={[{ currency: "CNY", amount: "100" }]}
      exchangeRates={{ CNY: "1" }}
      portfolios={[portfolio]}
      currentPortfolioId={portfolio.id}
      onRefreshFunds={vi.fn()}
      displayCurrency="CNY"
      {...overrides}
    />
  )
}

describe("Dashboard asset class visibility", () => {
  it("shows targeted classes including new ones and hides 0% untargeted classes", () => {
    renderDashboard({
      targetPcts: {
        stocks: 25,
        bonds: 25,
        cash: 0,
        commodities: 25,
        crypto: 0,
        real_estate: 25,
        other: 0,
      },
    })

    expect(screen.getByText("股票")).toBeInTheDocument()
    expect(screen.getByText("债券")).toBeInTheDocument()
    expect(screen.getByText("商品")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.queryByText("现金")).not.toBeInTheDocument()
    expect(screen.queryByText("加密货币")).not.toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()
  })

  it("shows new asset classes when targeted or holding positive value", () => {
    renderDashboard({
      assets: {
        stocks: "0",
        bonds: "0",
        cash: "0",
        commodities: "0",
        crypto: "50",
        real_estate: "0",
        other: "50",
      },
      totalAssets: "100",
      targetPcts: {
        stocks: 0,
        bonds: 0,
        cash: 0,
        commodities: 0,
        crypto: 0,
        real_estate: 100,
        other: 0,
      },
    })

    expect(screen.getByText("加密货币")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.getByText("其他")).toBeInTheDocument()
    expect(screen.queryByText("股票")).not.toBeInTheDocument()
    expect(screen.queryByText("债券")).not.toBeInTheDocument()
    expect(screen.queryByText("现金")).not.toBeInTheDocument()
    expect(screen.queryByText("商品")).not.toBeInTheDocument()
  })

  it("keeps a 0%-target class visible when held or actively filtered", () => {
    const { rerender } = render(
      <Dashboard
        assets={{
          stocks: "0",
          bonds: "0",
          cash: "200",
          commodities: "0",
        }}
        total="200"
        totalAssets="200"
        principal="200"
        totalFees="0"
        colorScheme="green-up"
        availableFunds={[]}
        exchangeRates={{ CNY: "1" }}
        portfolios={[portfolio]}
        currentPortfolioId={portfolio.id}
        onRefreshFunds={vi.fn()}
        displayCurrency="CNY"
        targetPcts={{
          stocks: 50,
          bonds: 50,
          cash: 0,
          commodities: 0,
        }}
      />
    )

    expect(screen.getByText("现金")).toBeInTheDocument()

    rerender(
      <Dashboard
        assets={{
          stocks: "0",
          bonds: "0",
          cash: "0",
          commodities: "0",
        }}
        total="100"
        totalAssets="0"
        principal="100"
        totalFees="0"
        colorScheme="green-up"
        availableFunds={[]}
        exchangeRates={{ CNY: "1" }}
        portfolios={[portfolio]}
        currentPortfolioId={portfolio.id}
        onRefreshFunds={vi.fn()}
        displayCurrency="CNY"
        targetPcts={{
          stocks: 50,
          bonds: 50,
          cash: 0,
          commodities: 0,
        }}
        activeAssetFilter="cash"
      />
    )

    expect(screen.getByText("现金")).toBeInTheDocument()
  })
})
