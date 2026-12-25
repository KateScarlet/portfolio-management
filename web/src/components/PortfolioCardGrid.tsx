import type { ReactNode } from "react"
import {
  ArrowDown,
  ArrowUp,
  Check,
  Columns2,
  GripVertical,
  LayoutGrid,
  LoaderCircle,
  Maximize2,
  RotateCcw,
} from "lucide-react"
import {
  PORTFOLIO_CARD_META,
  type PortfolioCardId,
  type PortfolioCardLayoutItem,
  getCardColSpanClass,
  moveCardByOffset,
  reorderCardLayout,
  toggleCardWidth,
} from "../lib/cardLayout"

interface PortfolioCardGridProps {
  cardLayout: PortfolioCardLayoutItem[]
  editingLayout: boolean
  layoutSaving: boolean
  layoutSaveError: string
  draggingCardId: PortfolioCardId | null
  dragOverCardId: PortfolioCardId | null
  onSetDraggingCardId: (id: PortfolioCardId | null) => void
  onSetDragOverCardId: (id: PortfolioCardId | null) => void
  onUpdateCardLayout: (
    updater: (prev: PortfolioCardLayoutItem[]) => PortfolioCardLayoutItem[]
  ) => void
  onResetCardLayout: () => void
  onDoneEditing: () => void
  renderCard: (id: PortfolioCardId) => ReactNode
}

export default function PortfolioCardGrid({
  cardLayout,
  editingLayout,
  layoutSaving,
  layoutSaveError,
  draggingCardId,
  dragOverCardId,
  onSetDraggingCardId,
  onSetDragOverCardId,
  onUpdateCardLayout,
  onResetCardLayout,
  onDoneEditing,
  renderCard,
}: PortfolioCardGridProps) {
  return (
    <div
      key="portfolio"
      className="view-content-enter view-content-enter-from-left flex flex-col gap-4 sm:gap-6"
    >
      {editingLayout && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-indigo-200 bg-indigo-50/80 px-4 py-2.5 text-xs text-indigo-900">
          <div className="flex flex-wrap items-center gap-2 font-medium">
            <LayoutGrid className="h-4 w-4 text-indigo-600" />
            <span>拖拽卡片或使用上下/宽窄按钮自定义位置，修改会自动保存到账户配置</span>
            {layoutSaving && (
              <span className="inline-flex items-center gap-1 text-indigo-600">
                <LoaderCircle className="h-3 w-3 animate-spin" />
                保存中...
              </span>
            )}
            {layoutSaveError && <span className="text-rose-600">保存失败：{layoutSaveError}</span>}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onResetCardLayout}
              className="inline-flex items-center gap-1 rounded-lg border border-indigo-200 bg-white px-2.5 py-1 text-xs font-medium text-indigo-700 transition-colors hover:bg-indigo-100/70"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              恢复默认
            </button>
            <button
              type="button"
              onClick={onDoneEditing}
              className="inline-flex items-center gap-1 rounded-lg bg-indigo-600 px-3 py-1 text-xs font-medium text-white transition-colors hover:bg-indigo-700"
            >
              <Check className="h-3.5 w-3.5" />
              完成
            </button>
          </div>
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 sm:gap-6 lg:grid-cols-12 lg:gap-7">
        {cardLayout.map((item, idx) => {
          const spanClass = getCardColSpanClass(cardLayout, idx)
          const isDragging = draggingCardId === item.id
          const isDragOver = dragOverCardId === item.id && draggingCardId !== item.id

          return (
            <div
              key={item.id}
              draggable={editingLayout}
              onDragStart={(e) => {
                if (!editingLayout) return
                onSetDraggingCardId(item.id)
                e.dataTransfer.effectAllowed = "move"
                e.dataTransfer.setData("text/plain", item.id)
              }}
              onDragOver={(e) => {
                if (!editingLayout || !draggingCardId) return
                e.preventDefault()
                e.dataTransfer.dropEffect = "move"
                if (dragOverCardId !== item.id) {
                  onSetDragOverCardId(item.id)
                }
              }}
              onDragLeave={() => {
                if (dragOverCardId === item.id) {
                  onSetDragOverCardId(null)
                }
              }}
              onDrop={(e) => {
                if (!editingLayout) return
                e.preventDefault()
                const sourceId = (draggingCardId ||
                  e.dataTransfer.getData("text/plain")) as PortfolioCardId
                if (sourceId && sourceId !== item.id) {
                  onUpdateCardLayout((prev) => reorderCardLayout(prev, sourceId, item.id))
                }
                onSetDraggingCardId(null)
                onSetDragOverCardId(null)
              }}
              onDragEnd={() => {
                onSetDraggingCardId(null)
                onSetDragOverCardId(null)
              }}
              className={`flex h-full flex-col transition-all ${spanClass} ${
                editingLayout
                  ? "rounded-2xl border-2 border-dashed border-indigo-200/90 bg-indigo-50/20 p-2"
                  : ""
              } ${isDragging ? "opacity-50" : ""} ${
                isDragOver ? "border-indigo-500 bg-indigo-50/60 ring-2 ring-indigo-300/60" : ""
              }`}
            >
              {editingLayout && (
                <div className="mb-2 flex items-center justify-between gap-2 rounded-xl bg-white/95 px-3 py-1.5 text-xs shadow-xs ring-1 ring-[#E6E9EF]">
                  <div className="flex cursor-grab items-center gap-1.5 font-medium text-[#14161A] active:cursor-grabbing">
                    <GripVertical className="h-3.5 w-3.5 text-indigo-500" />
                    <span>{PORTFOLIO_CARD_META[item.id].label}</span>
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      onClick={() =>
                        onUpdateCardLayout((prev) => moveCardByOffset(prev, item.id, -1))
                      }
                      disabled={idx === 0}
                      className="inline-flex h-6 w-6 items-center justify-center rounded-md text-[#5A6272] hover:bg-[#F1F3F6] hover:text-[#14161A] disabled:opacity-30"
                      title="向前移动"
                      aria-label={`向前移动${PORTFOLIO_CARD_META[item.id].label}`}
                    >
                      <ArrowUp className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        onUpdateCardLayout((prev) => moveCardByOffset(prev, item.id, 1))
                      }
                      disabled={idx === cardLayout.length - 1}
                      className="inline-flex h-6 w-6 items-center justify-center rounded-md text-[#5A6272] hover:bg-[#F1F3F6] hover:text-[#14161A] disabled:opacity-30"
                      title="向后移动"
                      aria-label={`向后移动${PORTFOLIO_CARD_META[item.id].label}`}
                    >
                      <ArrowDown className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => onUpdateCardLayout((prev) => toggleCardWidth(prev, item.id))}
                      className="hidden h-6 items-center gap-1 rounded-md px-2 text-[11px] font-medium text-[#5A6272] hover:bg-[#F1F3F6] hover:text-[#14161A] lg:inline-flex"
                      title={item.width === "full" ? "切换为半宽" : "切换为整行"}
                    >
                      {item.width === "full" ? (
                        <>
                          <Columns2 className="h-3 w-3" />
                          半宽
                        </>
                      ) : (
                        <>
                          <Maximize2 className="h-3 w-3" />
                          整行
                        </>
                      )}
                    </button>
                  </div>
                </div>
              )}
              <div className="flex h-full flex-col">{renderCard(item.id)}</div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
