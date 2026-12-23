import { useState } from "react"
import { ArrowUp, RefreshCw, Check, X, Loader2 } from "lucide-react"
import {
  MARKET_OPTIONS,
  MarketSourceConfig,
  SourceTestResult,
  SourceTestComplete,
} from "../../types"
import * as api from "../../api"
import { cn } from "../../utils"
import { BTN_SECONDARY } from "../ui/styles"

interface MarketSourcesSectionProps {
  marketSources: MarketSourceConfig | null
  marketSourceDraft: Record<string, string[]>
  onChangeDraft: (next: Record<string, string[]>) => void
}

function currencyPrefix(currency?: string): string {
  switch (currency) {
    case "USD":
      return "$"
    case "CNY":
    case "JPY":
      return "¥"
    case "HKD":
      return "HK$"
    case "EUR":
      return "€"
    case "GBP":
      return "£"
    default:
      return ""
  }
}

export default function MarketSourcesSection({
  marketSources,
  marketSourceDraft,
  onChangeDraft,
}: MarketSourcesSectionProps) {
  const [dragState, setDragState] = useState<{ market: string; src: string } | null>(null)
  const [dropTarget, setDropTarget] = useState<{ market: string; src: string } | null>(null)
  const [testingSources, setTestingSources] = useState(false)
  const [sourceTestResults, setSourceTestResults] = useState<Record<string, SourceTestResult>>({})
  const [sourceTestResultsOrder, setSourceTestResultsOrder] = useState<string[]>([])
  const [testProgress, setTestProgress] = useState<{
    tested: number
    total: number
    success: number
  } | null>(null)

  if (!marketSources) {
    return <div className="space-y-4" />
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
        <div className="mb-1.5 flex items-center justify-between gap-3">
          <label className="text-sm font-semibold text-[#14161A]">行情源配置</label>
          <button
            type="button"
            onClick={() => {
              const totalToTest = Object.values(marketSourceDraft).reduce(
                (sum, list) => sum + list.length,
                0
              )
              setTestingSources(true)
              setSourceTestResults({})
              setSourceTestResultsOrder([])
              setTestProgress({ tested: 0, total: totalToTest, success: 0 })
              void api.testMarketSourcesStream(marketSourceDraft, {
                onResult: (key, _source, _market, result) => {
                  setSourceTestResults((prev) => ({ ...prev, [key]: result }))
                  setSourceTestResultsOrder((prev) => [...prev, key])
                  setTestProgress((prev) => ({
                    tested: (prev?.tested ?? 0) + 1,
                    total: prev?.total ?? totalToTest,
                    success: (prev?.success ?? 0) + (result.success ? 1 : 0),
                  }))
                },
                onComplete: (summary: SourceTestComplete) => {
                  setTestProgress({
                    tested: summary.total,
                    total: summary.total,
                    success: summary.success,
                  })
                  setTestingSources(false)
                },
                onError: (err) => {
                  console.error("Test failed", err)
                  setTestingSources(false)
                },
              })
            }}
            disabled={testingSources}
            className={cn(BTN_SECONDARY, "h-8 px-2.5 text-xs")}
          >
            {testingSources ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RefreshCw className="h-3.5 w-3.5" />
            )}
            测试
          </button>
        </div>
        <p className="mb-4 text-xs text-[#767E8F]">
          拖动已选源调整优先级，点击取消选中，点击未选源添加。
        </p>
        <div className="space-y-3">
          {MARKET_OPTIONS.map((m) => {
            const available = marketSources.available[m.code] || []
            const selected = marketSourceDraft[m.code] || []
            return (
              <div key={m.code}>
                <div className="flex flex-col gap-1.5 sm:flex-row sm:items-center sm:gap-3">
                  <span className="text-xs font-medium text-[#4B5262] sm:w-20 sm:shrink-0">
                    {m.name}
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {[...selected, ...available.filter((s) => !selected.includes(s))].map((src) => {
                      const isSelected = selected.includes(src)
                      const selectedIdx = selected.indexOf(src)
                      const isDragging = dragState?.market === m.code && dragState?.src === src
                      const isDrop = dropTarget?.market === m.code && dropTarget?.src === src
                      return (
                        <div key={src} className="flex items-center gap-1">
                          <button
                            type="button"
                            draggable={isSelected && selected.length > 1}
                            onClick={() => {
                              let next: string[]
                              if (!isSelected) {
                                next = [...selected, src]
                              } else if (selected.length <= 1) {
                                return
                              } else {
                                next = selected.filter((s) => s !== src)
                              }
                              onChangeDraft({ ...marketSourceDraft, [m.code]: next })
                            }}
                            onDragStart={(e) => {
                              setDragState({ market: m.code, src })
                              e.dataTransfer.effectAllowed = "move"
                              e.dataTransfer.setData("text/plain", src)
                            }}
                            onDragOver={(e) => {
                              if (
                                dragState?.market === m.code &&
                                dragState.src !== src &&
                                isSelected
                              ) {
                                e.preventDefault()
                                e.dataTransfer.dropEffect = "move"
                                setDropTarget({ market: m.code, src })
                              }
                            }}
                            onDragLeave={() => {
                              if (dropTarget?.market === m.code && dropTarget.src === src) {
                                setDropTarget(null)
                              }
                            }}
                            onDrop={(e) => {
                              e.preventDefault()
                              if (
                                dragState?.market === m.code &&
                                dragState.src !== src &&
                                isSelected
                              ) {
                                const fromIdx = selected.indexOf(dragState.src)
                                const toIdx = selected.indexOf(src)
                                const next = [...selected]
                                next.splice(fromIdx, 1)
                                next.splice(toIdx, 0, dragState.src)
                                onChangeDraft({ ...marketSourceDraft, [m.code]: next })
                              }
                              setDragState(null)
                              setDropTarget(null)
                            }}
                            onDragEnd={() => {
                              setDragState(null)
                              setDropTarget(null)
                            }}
                            className={cn(
                              "rounded-full border px-2.5 py-1.5 text-xs font-medium transition-all sm:py-1",
                              isDragging
                                ? "border-dashed border-[#9AA2B1] opacity-40"
                                : isDrop
                                  ? "border-2 border-[#14161A] bg-[#14161A] text-white"
                                  : isSelected
                                    ? "cursor-grab border-[#14161A] bg-[#14161A] text-white active:cursor-grabbing"
                                    : "border-[#DCE0E8] bg-white text-[#5A6272] hover:border-[#BFC6D2] hover:text-[#14161A]"
                            )}
                          >
                            {marketSources.sourceNames[src] || src}
                          </button>
                          {isSelected && selected.length > 1 && selectedIdx > 0 && (
                            <button
                              type="button"
                              onClick={() => {
                                const next = [...selected]
                                ;[next[selectedIdx - 1], next[selectedIdx]] = [
                                  next[selectedIdx],
                                  next[selectedIdx - 1],
                                ]
                                onChangeDraft({ ...marketSourceDraft, [m.code]: next })
                              }}
                              aria-label={`提高 ${marketSources.sourceNames[src] || src} 优先级`}
                              title="提高优先级"
                              className="flex h-7 w-7 items-center justify-center rounded-full border border-[#DCE0E8] bg-white text-[#5A6272] transition-colors hover:bg-[#F4F5F7] hover:text-[#14161A] sm:hidden"
                            >
                              <ArrowUp className="h-3.5 w-3.5" />
                            </button>
                          )}
                        </div>
                      )
                    })}
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      </div>

      {(testingSources || sourceTestResultsOrder.length > 0) && (
        <div className="rounded-xl border border-[#EEF0F4] bg-[#FAFBFD]/60 p-4">
          <div className="mb-3 flex items-center justify-between">
            <label className="text-sm font-semibold text-[#14161A]">测试结果</label>
            {testProgress && (
              <span className="font-mono text-xs text-[#767E8F]">
                {testingSources
                  ? `测试中 ${testProgress.tested}/${testProgress.total}`
                  : `${testProgress.success}/${testProgress.total} 成功`}
              </span>
            )}
          </div>
          <div className="space-y-3">
            {(() => {
              const groups: Record<
                string,
                { key: string; src: string; result: SourceTestResult }[]
              > = {}
              for (const key of sourceTestResultsOrder) {
                const result = sourceTestResults[key]
                if (!result) continue
                const lastHyphen = key.lastIndexOf("-")
                const src = key.substring(0, lastHyphen)
                const mkt = key.substring(lastHyphen + 1)
                if (!groups[mkt]) groups[mkt] = []
                groups[mkt].push({ key, src, result })
              }
              return MARKET_OPTIONS.filter((m) => groups[m.code]).map((m) => (
                <div key={m.code}>
                  <div className="mb-1 text-xs font-medium text-[#4B5262]">{m.name}</div>
                  <div className="w-full space-y-1.5 sm:space-y-1">
                    {groups[m.code].map(({ key, src, result }) => (
                      <div
                        key={key}
                        className="flex w-full flex-wrap items-center gap-x-2 gap-y-1 pl-1 text-xs sm:flex-nowrap sm:pl-2"
                      >
                        {result.success ? (
                          <Check className="h-3.5 w-3.5 shrink-0 text-emerald-600" />
                        ) : (
                          <X className="h-3.5 w-3.5 shrink-0 text-red-500" />
                        )}
                        <span className="min-w-0 truncate text-[#4B5262] sm:w-20 sm:shrink-0">
                          {marketSources.sourceNames[src] || src}
                        </span>
                        <span className="min-w-0 truncate font-mono text-[#767E8F] sm:w-24 sm:shrink-0">
                          {result.symbol || ""}
                        </span>
                        <span
                          className={cn(
                            "min-w-0 truncate sm:w-24 sm:shrink-0",
                            result.success ? "text-[#14161A]" : "text-red-600"
                          )}
                          title={result.success ? "" : result.error || "未知错误"}
                        >
                          {result.success
                            ? result.rate
                              ? ""
                              : result.name || ""
                            : result.error || "失败"}
                        </span>
                        <span
                          className={cn(
                            "min-w-0 truncate font-mono sm:w-24 sm:shrink-0",
                            result.success ? "text-[#14161A]" : "text-red-600"
                          )}
                        >
                          {result.success
                            ? result.rate
                              ? `${result.rate}`
                              : result.price
                                ? `${currencyPrefix(result.currency)}${result.price}`
                                : ""
                            : ""}
                        </span>
                        {result.latency !== undefined && (
                          <span className="ml-auto shrink-0 font-mono text-[#767E8F]">
                            {result.latency}ms
                          </span>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              ))
            })()}
          </div>
        </div>
      )}
    </div>
  )
}
