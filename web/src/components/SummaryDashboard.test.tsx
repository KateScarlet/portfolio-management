import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import type { ReactNode } from "react"
import { beforeEach, describe, expect, it, vi } from "vite-plus/test"
import * as api from "../api"
import type { PortfolioAnalytics, PortfolioSummary } from "../types"
import SummaryDashboard from "./SummaryDashboard"

vi.mock("../api", () => ({
  fetchSummaryAnalytics: vi.fn(),
}))

vi.mock("recharts", async () => {
  const actual = await vi.importActual<typeof import("recharts")>("recharts")
  return {
    ...actual,
    ResponsiveContainer: ({ children }: { children: ReactNode }) => (
      <div style={{ width: 800, height: 320 }}>{children}</div>
    ),
  }
})

const summary: PortfolioSummary = {
  total: "150000",
  principal: "120000",
  assets: {
    stocks: "75000",
    bonds: "30000",
    cash: "30000",
    commodities: "15000",
  },
  portfolios: [
    {
      id: "smaller",
      name: "稳健组合",
      total: "50000",
      principal: "55000",
      assets: { stocks: "10000", bonds: "20000", cash: "15000", commodities: "5000" },
    },
    {
      id: "larger",
      name: "长期增长",
      total: "100000",
      principal: "65000",
      assets: { stocks: "65000", bonds: "10000", cash: "15000", commodities: "10000" },
    },
  ],
}

const SAMPLE_SUMMARY_ANALYTICS: PortfolioAnalytics = {
  currency: "CNY",
  range: "ALL",
  riskFreeRate: 0.02,
  pointCount: 3,
  snapshotCount: 2,
  spanDays: 60,
  series: [
    {
      timestamp: "2026-10-01T00:00:00Z",
      date: "2026-10-01",
      total: "120000",
      principal: "120000",
      profit: "0",
      nav: 1.0,
      twr: 0,
      drawdown: 0,
      isLive: false,
    },
    {
      timestamp: "2026-11-01T00:00:00Z",
      date: "2026-11-01",
      total: "135000",
      principal: "120000",
      profit: "15000",
      nav: 1.125,
      twr: 0.125,
      drawdown: 0,
      isLive: false,
    },
    {
      timestamp: "2026-12-01T00:00:00Z",
      date: "2026-12-01",
      total: "150000",
      principal: "120000",
      profit: "30000",
      nav: 1.25,
      twr: 0.25,
      drawdown: 0,
      isLive: true,
    },
  ],
  metrics: {
    currentTotal: "150000",
    currentPrincipal: "120000",
    netProfit: "30000",
    periodProfit: "30000",
    simpleReturn: 0.25,
    twr: 0.25,
    annualizedReturn: 2.8,
    xirr: 2.8,
    maxDrawdown: 0,
    currentDrawdown: 0,
    volatility: 0.12,
    sharpeRatio: 2.1,
    sortinoRatio: null,
    calmarRatio: null,
    winRate: 1,
  },
}

describe("SummaryDashboard", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(api.fetchSummaryAnalytics).mockResolvedValue(SAMPLE_SUMMARY_ANALYTICS)
  })

  it("provides loading and retry feedback", () => {
    const { rerender } = render(
      <SummaryDashboard
        summary={null}
        loading
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )
    expect(screen.getByText("正在汇总全部投资组合")).toBeInTheDocument()

    const onRetry = vi.fn()
    rerender(
      <SummaryDashboard
        summary={null}
        error="服务暂时不可用"
        onRetry={onRetry}
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )
    expect(screen.getByText("服务暂时不可用")).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "重新加载" }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  it("shows aggregate performance, allocation, and portfolios ordered by value", async () => {
    render(
      <SummaryDashboard
        summary={summary}
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )

    expect(screen.getByRole("dialog", { name: "投资组合汇总" })).toBeInTheDocument()
    expect(screen.getByText("+25.00%")).toHaveClass("text-emerald-600")
    expect(screen.getByText("50.0%")).toBeInTheDocument()

    const portfolioNames = screen
      .getAllByRole("heading", { level: 4 })
      .map((node) => node.textContent)
    expect(portfolioNames).toEqual(["长期增长", "稳健组合"])

    await waitFor(() =>
      expect(api.fetchSummaryAnalytics).toHaveBeenCalledWith({
        range: "ALL",
        currency: "CNY",
      })
    )
    await waitFor(() => expect(screen.getByText("全局净值曲线与收益分析")).toBeInTheDocument())
    expect(screen.getByText("单位净值 1.2500")).toBeInTheDocument()
  })

  it("refetches global aggregate analytics when switching range or benchmark", async () => {
    render(
      <SummaryDashboard
        summary={summary}
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )

    await waitFor(() => expect(screen.getByText("单位净值 1.2500")).toBeInTheDocument())

    fireEvent.click(screen.getByRole("button", { name: "近3月" }))
    await waitFor(() =>
      expect(api.fetchSummaryAnalytics).toHaveBeenCalledWith({
        range: "3M",
        currency: "CNY",
      })
    )

    fireEvent.change(screen.getByLabelText("全局对比基准"), { target: { value: "CSI300" } })
    await waitFor(() =>
      expect(api.fetchSummaryAnalytics).toHaveBeenCalledWith({
        range: "3M",
        currency: "CNY",
        benchmark: "CSI300",
      })
    )
  })

  it("closes with Escape and restores page scrolling on unmount", async () => {
    const onClose = vi.fn()
    const { unmount } = render(
      <SummaryDashboard
        summary={summary}
        colorScheme="red-up"
        displayCurrency="CNY"
        onClose={onClose}
      />
    )

    expect(document.body.style.overflow).toBe("hidden")
    fireEvent.keyDown(document, { key: "Escape" })
    expect(onClose).toHaveBeenCalledOnce()

    await waitFor(() => expect(api.fetchSummaryAnalytics).toHaveBeenCalledOnce())
    unmount()
    expect(document.body.style.overflow).toBe("")
  })

  it("renders global tag breakdown with group dimension switcher and preserves h4 headings", async () => {
    const taggedSummary: PortfolioSummary = {
      ...summary,
      holdingsTotal: "150000",
      tags: [
        {
          tag: {
            id: "t-us",
            userId: "u1",
            name: "美股核心",
            groupName: "地区",
            color: "#4F46E5",
            sortOrder: 0,
            createdAt: "",
          },
          value: "100000",
          cost: "80000",
          profit: "20000",
          returnRate: 0.25,
          weight: 100000 / 150000,
          holdingCount: 2,
        },
        {
          tag: {
            id: "t-tech",
            userId: "u1",
            name: "科技成长",
            groupName: "行业",
            color: "#0EA5E9",
            sortOrder: 0,
            createdAt: "",
          },
          value: "60000",
          cost: "50000",
          profit: "10000",
          returnRate: 0.2,
          weight: 0.4,
          holdingCount: 1,
        },
      ],
      untagged: {
        value: "50000",
        cost: "50000",
        profit: "0",
        returnRate: 0,
        weight: 50000 / 150000,
        holdingCount: 1,
      },
      groupUntagged: {
        地区: {
          value: "50000",
          cost: "50000",
          profit: "0",
          returnRate: 0,
          weight: 50000 / 150000,
          holdingCount: 1,
        },
        行业: {
          value: "90000",
          cost: "90000",
          profit: "0",
          returnRate: 0,
          weight: 0.6,
          holdingCount: 2,
        },
      },
    }

    render(
      <SummaryDashboard
        summary={taggedSummary}
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText("标签分布与盈亏透视")).toBeInTheDocument()
    expect(screen.getByText("美股核心")).toBeInTheDocument()
    expect(screen.getByText("科技成长")).toBeInTheDocument()

    // Switch to 地区 dimension -> only 美股核心 and 未标注（地区） remain
    fireEvent.click(screen.getByRole("button", { name: "地区" }))
    expect(screen.getByText("美股核心")).toBeInTheDocument()
    expect(screen.queryByText("科技成长")).not.toBeInTheDocument()
    expect(screen.getByText("未标注（地区）")).toBeInTheDocument()

    // Verify all <h4> elements are strictly portfolio names
    expect(screen.getAllByRole("heading", { level: 4 }).map((h) => h.textContent)).toEqual([
      "长期增长",
      "稳健组合",
    ])
    await waitFor(() => expect(api.fetchSummaryAnalytics).toHaveBeenCalledOnce())
  })

  it("displays optional new asset classes in allocation cards only when non-zero", async () => {
    const extendedSummary: PortfolioSummary = {
      ...summary,
      assets: {
        ...summary.assets,
        crypto: "10000",
        real_estate: "5000",
      },
    }

    render(
      <SummaryDashboard
        summary={extendedSummary}
        colorScheme="green-up"
        displayCurrency="CNY"
        onClose={vi.fn()}
      />
    )

    expect(screen.getByText("加密货币")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()
    await waitFor(() => expect(api.fetchSummaryAnalytics).toHaveBeenCalledOnce())
  })
})
