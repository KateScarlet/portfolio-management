import { render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vite-plus/test"
import type { HoldingLot, MergedHolding } from "../../types"
import LotRow from "./LotRow"

const manualHolding: MergedHolding = {
  id: "holding-1",
  accountId: "account-1",
  assetId: "cash",
  symbol: "",
  name: "手工理财",
  currency: "CNY",
  shares: "10",
  price: "100",
  value: "1000",
  cost: "1000",
  accounts: [],
}

describe("LotRow", () => {
  it("renders valuation lots with 估值调整 badge and hides edit/delete controls", () => {
    const valuationLot: HoldingLot = {
      id: "lot-val-1",
      type: "valuation",
      source: "valuation",
      date: "2026-06-01T00:00:00Z",
      shares: "0",
      cost: "0",
      valueAdded: "200",
      fee: "0",
    }

    render(
      <LotRow
        holding={manualHolding}
        holdingId="holding-1"
        lot={valuationLot}
        isEditing={false}
        onStartEdit={vi.fn()}
        onCancelEdit={vi.fn()}
        onSaveLot={vi.fn()}
        onRequestDeleteLot={vi.fn()}
        showToast={vi.fn()}
      />
    )

    expect(screen.getByText("估值调整")).toBeInTheDocument()
    expect(screen.queryByText("买入")).not.toBeInTheDocument()
    expect(screen.queryByText("卖出")).not.toBeInTheDocument()
    expect(screen.getByText("持仓估值管理")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "编辑" })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "删除" })).not.toBeInTheDocument()
  })

  it("never enters edit mode for valuation lots even when isEditing is true", () => {
    const valuationLot: HoldingLot = {
      id: "lot-val-2",
      type: "valuation",
      source: "valuation",
      date: "2026-06-01T00:00:00Z",
      shares: "0",
      cost: "0",
      valueAdded: "-500",
      fee: "0",
    }

    render(
      <LotRow
        holding={manualHolding}
        holdingId="holding-1"
        lot={valuationLot}
        isEditing={true}
        onStartEdit={vi.fn()}
        onCancelEdit={vi.fn()}
        onSaveLot={vi.fn()}
        onRequestDeleteLot={vi.fn()}
        showToast={vi.fn()}
      />
    )

    expect(screen.getByText("估值调整")).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "保存" })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "取消" })).not.toBeInTheDocument()
  })

  it("keeps edit/delete buttons for regular manual buy lots", () => {
    const buyLot: HoldingLot = {
      id: "lot-buy-1",
      type: "buy",
      source: "trade",
      date: "2026-06-01T00:00:00Z",
      shares: "10",
      cost: "1000",
      valueAdded: "1000",
      fee: "0",
    }

    render(
      <LotRow
        holding={manualHolding}
        holdingId="holding-1"
        lot={buyLot}
        isEditing={false}
        onStartEdit={vi.fn()}
        onCancelEdit={vi.fn()}
        onSaveLot={vi.fn()}
        onRequestDeleteLot={vi.fn()}
        showToast={vi.fn()}
      />
    )

    expect(screen.getByText("买入")).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "编辑" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "删除" })).toBeInTheDocument()
  })
})
