import type { MergedHolding } from "../../types"
import { cn } from "../../utils"
import { BTN_GHOST, BTN_PRIMARY, INPUT_COMPACT_CLASS } from "../ui/styles"

interface HoldingValuationEditorProps {
  holding: MergedHolding
  editingHoldingId: string | null
  value: string
  fullWidth?: boolean
  onHoldingIdChange: (holdingId: string, nextValue: string) => void
  onValueChange: (value: string) => void
  onSave: () => void
  onCancel: () => void
}

export default function HoldingValuationEditor({
  holding,
  editingHoldingId,
  value,
  fullWidth = false,
  onHoldingIdChange,
  onValueChange,
  onSave,
  onCancel,
}: HoldingValuationEditorProps) {
  return (
    <div
      className={cn("flex items-center gap-1.5 font-sans", fullWidth ? "flex-wrap" : "justify-end")}
      onClick={(e) => e.stopPropagation()}
    >
      {holding.accounts && holding.accounts.length > 1 && (
        <select
          value={editingHoldingId || holding.accounts[0].holdingId}
          onChange={(e) => {
            const nextHid = e.target.value
            const acc = holding.accounts.find((a) => a.holdingId === nextHid)
            onHoldingIdChange(nextHid, acc ? acc.value.toString() : value)
          }}
          className={cn(INPUT_COMPACT_CLASS, fullWidth ? "h-9 min-w-28 text-xs" : "h-8 text-xs")}
        >
          {holding.accounts.map((acc) => (
            <option key={acc.holdingId} value={acc.holdingId}>
              {acc.accountName || "未分配"}
            </option>
          ))}
        </select>
      )}
      <input
        type="number"
        inputMode="decimal"
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        className={cn(
          INPUT_COMPACT_CLASS,
          fullWidth
            ? "h-9 min-w-24 flex-1 text-right font-mono"
            : "h-8 w-24 text-right font-mono text-xs"
        )}
        autoFocus
      />
      <button
        type="button"
        onClick={onSave}
        className={cn(
          BTN_PRIMARY,
          fullWidth ? "h-9 rounded-lg px-3 text-xs" : "h-8 rounded-lg px-2.5 text-xs"
        )}
      >
        保存
      </button>
      <button
        type="button"
        onClick={onCancel}
        className={cn(
          BTN_GHOST,
          fullWidth ? "h-9 rounded-lg px-2.5 text-xs" : "h-8 rounded-lg px-2 text-xs"
        )}
      >
        取消
      </button>
    </div>
  )
}
