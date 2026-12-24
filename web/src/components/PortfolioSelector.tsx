import { ChevronDown } from "lucide-react"
import { Portfolio } from "../types"
import { cn } from "../utils"

interface Props {
  portfolios: Portfolio[]
  current: Portfolio | null
  onSelect: (p: Portfolio) => void
  onManage: () => void
  className?: string
}

export default function PortfolioSelector({
  portfolios,
  current,
  onSelect,
  onManage,
  className,
}: Props) {
  if (portfolios.length === 0) return null

  return (
    <div
      className={cn(
        "inline-flex min-w-0 max-w-full items-center rounded-xl border border-[#DCE0E8] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.03)] transition-all hover:border-[#BFC6D2] focus-within:border-[#14161A] focus-within:ring-3 focus-within:ring-[#14161A]/8",
        className
      )}
    >
      <div className="relative flex min-w-0 flex-1 items-center">
        <select
          value={current?.id || ""}
          onChange={(e) => {
            const p = portfolios.find((p) => p.id === e.target.value)
            if (p) onSelect(p)
          }}
          aria-label="选择投资组合"
          className="w-full min-w-0 truncate appearance-none bg-transparent py-1.5 pl-3 pr-7 text-base font-medium text-[#14161A] focus:outline-none sm:text-sm"
        >
          {portfolios.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <ChevronDown className="pointer-events-none absolute right-2 h-3.5 w-3.5 text-[#767E8F]" />
      </div>
      <span className="h-4 w-px shrink-0 bg-[#E6E9EF]" aria-hidden="true" />
      <button
        type="button"
        onClick={onManage}
        className="shrink-0 whitespace-nowrap rounded-r-xl px-2.5 py-2 text-xs font-medium text-[#5A6272] transition-colors hover:bg-[#F8F9FB] hover:text-[#14161A] sm:py-1.5"
        title="管理投资组合"
      >
        管理
      </button>
    </div>
  )
}
