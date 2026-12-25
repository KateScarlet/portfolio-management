import { describe, it, expect, vi, beforeEach } from "vite-plus/test"
import { render, screen, fireEvent, waitFor } from "@testing-library/react"
import type { ReactNode } from "react"
import PerformancePanel from "./PerformancePanel"
import * as api from "../api"
import { PortfolioAnalytics } from "../types"

const showToast = vi.fn()

vi.mock("./toast-context", () => ({
  useToast: () => ({ showToast }),
}))

vi.mock("../api", () => ({
  fetchPortfolioAnalytics: vi.fn(),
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

const SAMPLE_ANALYTICS: PortfolioAnalytics = {
  currency: "CNY",
  range: "ALL",
  riskFreeRate: 0.02,
  pointCount: 4,
  snapshotCount: 3,
  spanDays: 120,
  series: [
    {
      timestamp: "2026-06-01T00:00:00Z",
      date: "2026-06-01",
      total: "100000",
      principal: "100000",
      profit: "0",
      nav: 1.0,
      twr: 0,
      drawdown: 0,
      isLive: false,
    },
    {
      timestamp: "2026-07-01T00:00:00Z",
      date: "2026-07-01",
      total: "110000",
      principal: "100000",
      profit: "10000",
      nav: 1.1,
      twr: 0.1,
      drawdown: 0,
      isLive: false,
    },
    {
      timestamp: "2026-08-01T00:00:00Z",
      date: "2026-08-01",
      total: "99000",
      principal: "100000",
      profit: "-1000",
      nav: 0.99,
      twr: -0.01,
      drawdown: -0.1,
      isLive: false,
    },
    {
      timestamp: "2026-09-29T00:00:00Z",
      date: "2026-09-29",
      total: "121000",
      principal: "100000",
      profit: "21000",
      nav: 1.21,
      twr: 0.21,
      drawdown: 0,
      isLive: true,
    },
  ],
  metrics: {
    currentTotal: "121000",
    currentPrincipal: "100000",
    netProfit: "21000",
    periodProfit: "21000",
    simpleReturn: 0.21,
    twr: 0.21,
    annualizedReturn: 0.785,
    xirr: 0.76,
    maxDrawdown: -0.1,
    maxDrawdownPeakDate: "2026-07-01",
    maxDrawdownTroughDate: "2026-08-01",
    currentDrawdown: 0,
    volatility: 0.18,
    sharpeRatio: 2.15,
    sortinoRatio: 3.4,
    calmarRatio: 7.85,
    winRate: 0.6667,
  },
}

describe("PerformancePanel", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(api.fetchPortfolioAnalytics).mockResolvedValue(SAMPLE_ANALYTICS)
  })

  it("renders all 8 institutional KPI metrics and respects color scheme", async () => {
    const { rerender } = render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())
    expect(screen.getByText("+21.00%")).toHaveClass("text-emerald-600")
    expect(screen.getByText("单位净值 1.2100")).toBeInTheDocument()
    expect(screen.getByText("+78.50%")).toBeInTheDocument()
    expect(screen.getByText("+76.00%")).toBeInTheDocument()
    expect(screen.getByText("-10.00%")).toBeInTheDocument()
    expect(screen.getByText("2026-07-01 → 2026-08-01")).toBeInTheDocument()
    expect(screen.getByText("2.15")).toBeInTheDocument()
    expect(screen.getByText("优秀")).toBeInTheDocument()
    expect(screen.getByText("无风险利率 2.0%")).toBeInTheDocument()
    expect(screen.getByText("3.40")).toBeInTheDocument()
    expect(screen.getByText("7.85")).toBeInTheDocument()
    expect(screen.getByText("18.00%")).toBeInTheDocument()
    expect(screen.getByText("期间胜率 66.67%")).toBeInTheDocument()

    rerender(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="red-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )
    await waitFor(() => expect(screen.getByText("+21.00%")).toHaveClass("text-red-600"))
  })

  it("refetches analytics when time range changes", async () => {
    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() =>
      expect(api.fetchPortfolioAnalytics).toHaveBeenCalledWith("p1", {
        range: "ALL",
        currency: "CNY",
      })
    )

    fireEvent.click(screen.getByRole("button", { name: "近3月" }))
    await waitFor(() =>
      expect(api.fetchPortfolioAnalytics).toHaveBeenCalledWith("p1", {
        range: "3M",
        currency: "CNY",
      })
    )

    fireEvent.click(screen.getByRole("button", { name: "近1年" }))
    await waitFor(() =>
      expect(api.fetchPortfolioAnalytics).toHaveBeenCalledWith("p1", {
        range: "1Y",
        currency: "CNY",
      })
    )
  })

  it("switches chart modes cleanly", async () => {
    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())

    const valueTab = screen.getByRole("tab", { name: "资产总值" })
    fireEvent.click(valueTab)
    expect(valueTab).toHaveAttribute("aria-selected", "true")

    const ddTab = screen.getByRole("tab", { name: "回撤走势" })
    fireEvent.click(ddTab)
    expect(ddTab).toHaveAttribute("aria-selected", "true")

    const navTab = screen.getByRole("tab", { name: "单位净值" })
    fireEvent.click(navTab)
    expect(navTab).toHaveAttribute("aria-selected", "true")
  })

  it("renders em-dashes and sparse empty-chart CTA when series has fewer than 2 points", async () => {
    const onSaveRecord = vi.fn().mockResolvedValue(undefined)
    vi.mocked(api.fetchPortfolioAnalytics).mockResolvedValue({
      ...SAMPLE_ANALYTICS,
      pointCount: 1,
      snapshotCount: 0,
      spanDays: 0,
      series: [SAMPLE_ANALYTICS.series[0]],
      metrics: {
        currentTotal: "100000",
        currentPrincipal: "100000",
        netProfit: "0",
        periodProfit: "0",
        simpleReturn: 0,
        twr: null,
        annualizedReturn: null,
        xirr: null,
        maxDrawdown: null,
        currentDrawdown: null,
        volatility: null,
        sharpeRatio: null,
        sortinoRatio: null,
        calmarRatio: null,
        winRate: null,
      },
    })

    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={onSaveRecord}
        refreshToken="0:100000:100000"
      />
    )

    await waitFor(() =>
      expect(
        screen.getByText(
          "记录至少 2 个不同日期的快照后即可绘制历史净值曲线，也可在设置中开启定时自动快照"
        )
      ).toBeInTheDocument()
    )
    expect(screen.getAllByText("—").length).toBeGreaterThanOrEqual(8)

    fireEvent.click(screen.getByRole("button", { name: "立即记录快照" }))
    await waitFor(() => expect(onSaveRecord).toHaveBeenCalledOnce())
    expect(showToast).toHaveBeenCalledWith("已记录当前资产快照", "success")
  })

  it("renders error banner and allows retrying", async () => {
    vi.mocked(api.fetchPortfolioAnalytics)
      .mockRejectedValueOnce(new Error("网络异常"))
      .mockResolvedValueOnce(SAMPLE_ANALYTICS)

    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("网络异常"))

    fireEvent.click(screen.getByRole("button", { name: "重新加载" }))
    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())
  })

  it("toggles inline KPI metric explanation when tapping the info button", async () => {
    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())

    const infoBtn = screen.getByRole("button", {
      name: "采用 Modified Dietz 链式法消除外部资金进出影响，反映组合真实投资能力",
    })
    expect(infoBtn).toHaveAttribute("aria-expanded", "false")
    expect(
      screen.queryByText("采用 Modified Dietz 链式法消除外部资金进出影响，反映组合真实投资能力")
    ).not.toBeInTheDocument()

    fireEvent.click(infoBtn)
    expect(infoBtn).toHaveAttribute("aria-expanded", "true")
    expect(
      screen.getByText("采用 Modified Dietz 链式法消除外部资金进出影响，反映组合真实投资能力")
    ).toBeInTheDocument()

    fireEvent.click(infoBtn)
    expect(infoBtn).toHaveAttribute("aria-expanded", "false")
    expect(
      screen.queryByText("采用 Modified Dietz 链式法消除外部资金进出影响，反映组合真实投资能力")
    ).not.toBeInTheDocument()
  })

  it("renders autoSnapshotLabel badge when provided", async () => {
    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
        autoSnapshotLabel="每日 21:00"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())
    expect(screen.getByText("自动快照 · 每日 21:00")).toBeInTheDocument()
  })

  it("fetches benchmark data when selected and displays comparison metrics", async () => {
    vi.mocked(api.fetchPortfolioAnalytics)
      .mockResolvedValueOnce(SAMPLE_ANALYTICS)
      .mockResolvedValueOnce({
        ...SAMPLE_ANALYTICS,
        series: SAMPLE_ANALYTICS.series.map((p, i) => ({
          ...p,
          benchmarkNav: 1 + i * 0.04,
          benchmarkTwr: i * 0.04,
          benchmarkDrawdown: 0,
        })),
        benchmark: {
          id: "SP500",
          name: "标普 500",
          symbol: "^GSPC",
          currency: "USD",
          return: 0.12,
          annualizedReturn: 0.4,
          excessReturn: 0.09,
          alpha: 0.15,
          beta: 0.85,
          maxDrawdown: -0.05,
          volatility: 0.14,
          informationRatio: 1.25,
        },
      })

    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())

    fireEvent.change(screen.getByLabelText("对比基准"), { target: { value: "SP500" } })
    await waitFor(() =>
      expect(api.fetchPortfolioAnalytics).toHaveBeenCalledWith("p1", {
        range: "ALL",
        currency: "CNY",
        benchmark: "SP500",
      })
    )
    await waitFor(() => expect(screen.getByText("对比基准 · 标普 500")).toBeInTheDocument())
    expect(screen.getByText("超额收益")).toBeInTheDocument()
    expect(screen.getByText("+9.00%")).toBeInTheDocument()
    expect(screen.getByText("年化 Alpha")).toBeInTheDocument()
    expect(screen.getByText("+15.00%")).toBeInTheDocument()
    expect(screen.getByText("0.85")).toBeInTheDocument()
    expect(screen.getByText("1.25")).toBeInTheDocument()
  })

  it("renders graceful benchmark warning without breaking KPI metrics when benchmark fails", async () => {
    vi.mocked(api.fetchPortfolioAnalytics).mockResolvedValueOnce({
      ...SAMPLE_ANALYTICS,
      benchmark: {
        id: "CSI300",
        name: "沪深 300",
        symbol: "000300.SH",
        currency: "CNY",
        return: null,
        annualizedReturn: null,
        excessReturn: null,
        alpha: null,
        beta: null,
        maxDrawdown: null,
        volatility: null,
        informationRatio: null,
        error: "基准历史行情暂不可用",
      },
    })

    render(
      <PerformancePanel
        portfolioId="p1"
        displayCurrency="CNY"
        colorScheme="green-up"
        onSaveRecord={vi.fn()}
        refreshToken="3:121000:100000"
      />
    )

    await waitFor(() => expect(screen.getByText("+21.00%")).toBeInTheDocument())
    expect(screen.getByRole("status")).toHaveTextContent(
      "基准「沪深 300」数据暂不可用：基准历史行情暂不可用"
    )
  })
})
