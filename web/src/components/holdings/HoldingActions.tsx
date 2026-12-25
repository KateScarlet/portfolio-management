import { Lock } from "lucide-react"
import type { MergedHolding } from "../../types"
import { cn } from "../../utils"
import { ACTION_PILL, ACTION_PILL_DANGER } from "../ui/styles"

interface HoldingActionsProps {
  holding: MergedHolding
  variant: "table" | "card"
  isAllAPIManaged: boolean
  canMoveHoldings: boolean
  canReassignPortfolio: boolean
  onBuy: (h: MergedHolding) => void
  onStartEditValue: (h: MergedHolding) => void
  onSell: (h: MergedHolding) => void
  onDividend: (h: MergedHolding) => void
  onEditCost: (h: MergedHolding) => void
  onEditTags?: (h: MergedHolding) => void
  onMove: (h: MergedHolding) => void
  onHide?: (h: MergedHolding) => void
  onDelete: (h: MergedHolding) => void
}

export default function HoldingActions({
  holding,
  variant,
  isAllAPIManaged,
  canMoveHoldings,
  canReassignPortfolio,
  onBuy,
  onStartEditValue,
  onSell,
  onDividend,
  onEditCost,
  onEditTags,
  onMove,
  onHide,
  onDelete,
}: HoldingActionsProps) {
  if (isAllAPIManaged) {
    return (
      <div
        className={
          variant === "table"
            ? "inline-flex items-center gap-1"
            : "flex flex-wrap items-center gap-1.5"
        }
      >
        <span
          className="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700"
          title="该持仓归属 API 自动同步账户，持仓数量由同步维护"
        >
          <Lock className="h-3 w-3" /> {variant === "table" ? "API 只读" : "API 托管只读"}
        </span>
        {onEditTags && (
          <button
            type="button"
            onClick={() => onEditTags(holding)}
            className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
            title="编辑持仓标签"
          >
            标签
          </button>
        )}
        <button
          type="button"
          onClick={() => onEditCost(holding)}
          className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
          title="手工覆盖期初/持仓成本价（后续同步将保留）"
        >
          改成本
        </button>
        {canReassignPortfolio && (
          <button
            type="button"
            onClick={() => onMove(holding)}
            className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
            title="将此 API 持仓分配到其他投资组合"
          >
            换组合
          </button>
        )}
        {onHide && (
          <button
            type="button"
            onClick={() => onHide(holding)}
            className={cn(ACTION_PILL, "hover:bg-slate-100 hover:text-[#14161A]")}
            title="隐藏此 API 持仓，不计入总资产与统计（可在账户视图或编辑账户中恢复）"
          >
            隐藏
          </button>
        )}
      </div>
    )
  }

  const buttons = (
    <>
      <button
        type="button"
        onClick={() => onBuy(holding)}
        className={cn(ACTION_PILL, "hover:bg-emerald-50 hover:text-emerald-700")}
        title="买入"
      >
        买入
      </button>
      {!holding.symbol && (
        <button
          type="button"
          onClick={() => onStartEditValue(holding)}
          className={cn(ACTION_PILL, "hover:bg-sky-50 hover:text-sky-700")}
          title="更新估值"
        >
          估值
        </button>
      )}
      <button
        type="button"
        onClick={() => onSell(holding)}
        className={cn(ACTION_PILL, "hover:bg-orange-50 hover:text-orange-700")}
        title="卖出"
      >
        卖出
      </button>
      <button
        type="button"
        onClick={() => onDividend(holding)}
        className={cn(ACTION_PILL, "hover:bg-amber-50 hover:text-amber-700")}
        title="分红"
      >
        分红
      </button>
      {onEditTags && (
        <button
          type="button"
          onClick={() => onEditTags(holding)}
          className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
          title="编辑持仓标签"
        >
          标签
        </button>
      )}
      {canMoveHoldings && (
        <button
          type="button"
          onClick={() => onMove(holding)}
          className={cn(ACTION_PILL, "hover:bg-indigo-50 hover:text-indigo-700")}
          title="调整组合或账户"
        >
          移动
        </button>
      )}
      <button
        type="button"
        onClick={() => onDelete(holding)}
        className={variant === "card" ? cn(ACTION_PILL_DANGER, "ml-auto") : ACTION_PILL_DANGER}
        title="删除"
      >
        删除
      </button>
    </>
  )

  return variant === "table" ? (
    <div className="inline-flex items-center gap-0.5">{buttons}</div>
  ) : (
    buttons
  )
}
