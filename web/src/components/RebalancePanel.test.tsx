import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { describe, it, expect, vi } from "vite-plus/test"
import { MergedHolding } from "../types"
import RebalancePanel from "./RebalancePanel"

vi.mock("./AssetIcon", () => ({
  default: ({ assetId }: { assetId: string }) => <div data-testid={`icon-${assetId}`} />,
}))

const defaultTargetPcts = {
  stocks: 25,
  bonds: 25,
  cash: 25,
  commodities: 25,
}

describe("RebalancePanel", () => {
  it("returns null when total is zero", () => {
    const { container } = render(
      <RebalancePanel
        assets={{ stocks: "0", bonds: "0", cash: "0", commodities: "0" }}
        total="0"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    expect(container.innerHTML).toBe("")
  })

  it("shows healthy message when all assets are within threshold", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "2500", bonds: "2500", cash: "2500", commodities: "2500" }}
        total="10000"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    expect(screen.getByText("资产比例健康，无需调整")).toBeInTheDocument()
  })

  it("shows '补仓' when asset exceeds target upward", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "3500", bonds: "2500", cash: "2500", commodities: "1500" }}
        total="10000"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    expect(screen.getByText("补仓")).toBeInTheDocument()
  })

  it("shows '减仓' when asset exceeds target downward", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "1500", bonds: "2500", cash: "3000", commodities: "3000" }}
        total="10000"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    const sellButtons = screen.getAllByText("减仓")
    expect(sellButtons.length).toBeGreaterThan(0)
  })

  it("shows '保持' when drift is within threshold", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "2400", bonds: "2500", cash: "2600", commodities: "2500" }}
        total="10000"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    const keepButtons = screen.getAllByText("保持")
    expect(keepButtons.length).toBeGreaterThan(0)
  })

  it("shows '补仓' when drift is just above threshold", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "3100", bonds: "2500", cash: "2500", commodities: "1900" }}
        total="10000"
        driftThreshold={5}
        colorScheme="red-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    expect(screen.getByText("补仓")).toBeInTheDocument()
  })

  it("supports buy-only water-filling with available funds banner and full-rebalance preset", () => {
    render(
      <RebalancePanel
        assets={{ stocks: "5000", bonds: "3000", cash: "1000", commodities: "1000" }}
        total="12000"
        availableFundsTotal="2000"
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )

    expect(screen.getByText(/可优先只买不卖降低偏离/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "使用可用资金" }))

    expect(screen.getByLabelText("新增投入资金")).toHaveValue(2000)
    expect(screen.getAllByText("补仓")).toHaveLength(2)
    expect(screen.queryByText("减仓")).not.toBeInTheDocument()

    // Click full rebalance preset -> 10000 needed to bring drift to 0%
    fireEvent.click(screen.getByRole("button", { name: /完全达标/ }))
    expect(screen.getByLabelText("新增投入资金")).toHaveValue(10000)
    expect(screen.getByText(/→ 0.0%/)).toBeInTheDocument()
  })

  it("supports sell-only withdrawal mode, holding breakdown expansion, jump action, and copy plan", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    })

    const onInspectAsset = vi.fn()
    const holdings: MergedHolding[] = [
      {
        id: "h-1",
        assetId: "stocks",
        symbol: "510300",
        name: "沪深300ETF",
        currency: "CNY",
        shares: "1000",
        price: "6",
        value: "6000",
        cost: "5000",
        accountId: "a1",
        accounts: [],
      },
    ]

    render(
      <RebalancePanel
        assets={{ stocks: "6000", bonds: "2000", cash: "2000", commodities: "0" }}
        total="10000"
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={{ stocks: 40, bonds: 40, cash: 20, commodities: 0 }}
        displayCurrency="CNY"
        holdings={holdings}
        onInspectAsset={onInspectAsset}
      />
    )

    fireEvent.click(screen.getByRole("tab", { name: "提现减仓" }))
    fireEvent.click(screen.getByRole("button", { name: "提现 20%" }))
    expect(screen.getByLabelText("计划提现金额")).toHaveValue(2000)
    expect(screen.getByText("减仓")).toBeInTheDocument()

    // Expand stocks category to inspect holding breakdown and jump link
    fireEvent.click(screen.getByText("股票"))
    expect(screen.getByText("标的执行拆分建议")).toBeInTheDocument()
    expect(screen.getByText("510300")).toBeInTheDocument()
    expect(screen.getByText(/333\.3333 份/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "在明细中查看" }))
    expect(onInspectAsset).toHaveBeenCalledWith("stocks")

    // Copy plan
    fireEvent.click(screen.getByRole("button", { name: "复制方案" }))
    await waitFor(() => expect(writeText).toHaveBeenCalledOnce())
    expect(writeText.mock.calls[0][0]).toContain("提现减仓")
    expect(writeText.mock.calls[0][0]).toContain("510300")
  })

  it("shows new asset classes only when held or targeted", () => {
    const { rerender } = render(
      <RebalancePanel
        assets={{ stocks: "2500", bonds: "2500", cash: "2500", commodities: "2500" }}
        total="10000"
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={defaultTargetPcts}
        displayCurrency="CNY"
      />
    )
    expect(screen.queryByText("加密货币")).not.toBeInTheDocument()
    expect(screen.queryByText("房地产/REITs")).not.toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()

    rerender(
      <RebalancePanel
        assets={{
          stocks: "4000",
          bonds: "2000",
          cash: "2000",
          commodities: "0",
          crypto: "2000",
        }}
        total="10000"
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={{
          stocks: 40,
          bonds: 20,
          cash: 20,
          commodities: 0,
          crypto: 10,
          real_estate: 10,
        }}
        displayCurrency="CNY"
      />
    )
    expect(screen.getByText("加密货币")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.queryByText("商品")).not.toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()
  })

  it("hides zero-value untargeted legacy asset classes and shows them when held", () => {
    const { rerender } = render(
      <RebalancePanel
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
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={{
          stocks: 25,
          bonds: 25,
          cash: 0,
          commodities: 25,
          crypto: 0,
          real_estate: 25,
          other: 0,
        }}
        displayCurrency="CNY"
      />
    )

    expect(screen.getByText("股票")).toBeInTheDocument()
    expect(screen.getByText("债券")).toBeInTheDocument()
    expect(screen.getByText("商品")).toBeInTheDocument()
    expect(screen.getByText("房地产/REITs")).toBeInTheDocument()
    expect(screen.queryByText("现金")).not.toBeInTheDocument()
    expect(screen.queryByText("加密货币")).not.toBeInTheDocument()
    expect(screen.queryByText("其他")).not.toBeInTheDocument()

    rerender(
      <RebalancePanel
        assets={{
          stocks: "0",
          bonds: "0",
          cash: "1000",
          commodities: "0",
          crypto: "0",
          real_estate: "0",
          other: "0",
        }}
        total="1000"
        driftThreshold={5}
        colorScheme="green-up"
        targetPcts={{
          stocks: 25,
          bonds: 25,
          cash: 0,
          commodities: 25,
          crypto: 0,
          real_estate: 25,
          other: 0,
        }}
        displayCurrency="CNY"
      />
    )

    expect(screen.getByText("现金")).toBeInTheDocument()
  })
})
