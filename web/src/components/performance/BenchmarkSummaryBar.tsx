import { AlertTriangle, GitCompare } from "lucide-react"
import type { AnalyticsBenchmark, ColorScheme } from "../../types"
import { cn, formatPercent, getProfitColor } from "../../utils"

interface BenchmarkSummaryBarProps {
  benchmark?: AnalyticsBenchmark
  colorScheme: ColorScheme
}

function formatSignedPercent(value: number): string {
  return `${value > 0 ? "+" : ""}${formatPercent(value)}`
}

export default function BenchmarkSummaryBar({ benchmark, colorScheme }: BenchmarkSummaryBarProps) {
  if (!benchmark) return null

  if (benchmark.error) {
    return (
      <div
        role="status"
        className="flex items-center gap-2 rounded-xl border border-amber-200/80 bg-amber-50/70 px-3.5 py-2.5 text-xs text-amber-800"
      >
        <AlertTriangle className="h-4 w-4 shrink-0 text-amber-600" />
        <span>
          基准「{benchmark.name}」数据暂不可用：{benchmark.error}
        </span>
      </div>
    )
  }

  const items = [
    {
      label: "基准收益",
      value: benchmark.return !== null ? formatSignedPercent(benchmark.return) : "—",
      valueClass:
        benchmark.return !== null
          ? getProfitColor(benchmark.return >= 0, colorScheme)
          : "text-[#9AA2B1]",
      title: `基准同期累计涨跌幅（${benchmark.currency}）`,
    },
    {
      label: "超额收益",
      value: benchmark.excessReturn !== null ? formatSignedPercent(benchmark.excessReturn) : "—",
      valueClass:
        benchmark.excessReturn !== null
          ? getProfitColor(benchmark.excessReturn >= 0, colorScheme)
          : "text-[#9AA2B1]",
      title: "组合 TWR - 基准收益",
    },
    {
      label: "年化 Alpha",
      value: benchmark.alpha !== null ? formatSignedPercent(benchmark.alpha) : "—",
      valueClass:
        benchmark.alpha !== null
          ? getProfitColor(benchmark.alpha >= 0, colorScheme)
          : "text-[#9AA2B1]",
      title:
        "CAPM 年化 Jensen's Alpha：组合年化收益 - [无风险利率 + Beta × (基准年化收益 - 无风险利率)]",
    },
    {
      label: "Beta",
      value: benchmark.beta !== null ? benchmark.beta.toFixed(2) : "—",
      valueClass: benchmark.beta !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      title: "相对基准的系统性风险敞口（Cov / Var）",
    },
    {
      label: "信息比率 (IR)",
      value: benchmark.informationRatio !== null ? benchmark.informationRatio.toFixed(2) : "—",
      valueClass: benchmark.informationRatio !== null ? "text-[#14161A]" : "text-[#9AA2B1]",
      title: "（组合年化收益 - 基准年化收益）/ 年化跟踪误差",
    },
  ]

  return (
    <div className="rounded-xl border border-indigo-200/70 bg-indigo-50/35 px-3.5 py-3 sm:px-4">
      <div className="mb-2.5 flex flex-wrap items-center justify-between gap-2">
        <div className="inline-flex items-center gap-1.5 text-xs font-semibold text-indigo-800">
          <GitCompare className="h-3.5 w-3.5" />
          <span>对比基准 · {benchmark.name}</span>
        </div>
        <span className="font-mono text-[11px] text-indigo-700/80">
          {benchmark.symbol} ({benchmark.currency})
        </span>
      </div>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-5">
        {items.map((item) => (
          <div key={item.label} title={item.title} className="min-w-0">
            <p className="truncate text-[11px] text-[#5A6272]">{item.label}</p>
            <p className={cn("mt-0.5 truncate font-mono text-sm font-semibold", item.valueClass)}>
              {item.value}
            </p>
          </div>
        ))}
      </div>
    </div>
  )
}
