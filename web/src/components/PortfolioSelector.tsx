import { ChevronDown } from "lucide-react"
import { Portfolio } from "../types"

interface Props {
  portfolios: Portfolio[]
  current: Portfolio | null
  onSelect: (p: Portfolio) => void
  onManage: () => void
}

export default function PortfolioSelector({ portfolios, current, onSelect, onManage }: Props) {
  if (portfolios.length === 0) return null

  return (
    <div className="inline-flex items-center rounded-xl border border-[#DCE0E8] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.03)] transition-colors hover:border-[#BFC6D2]">
      <div className="relative flex items-center">
        <select
          value={current?.id || ""}
          onChange={(e) => {
            const p = portfolios.find((p) => p.id === e.target.value)
            if (p) onSelect(p)
          }}
          aria-label="选择投资组合"
          className="appearance-none bg-transparent py-1.5 pl-3 pr-7 text-sm font-medium text-[#14161A] focus:outline-none"
        >
          {portfolios.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <ChevronDown className="pointer-events-none absolute right-2 h-3.5 w-3.5 text-[#767E8F]" />
      </div>
      <span className="h-4 w-px bg-[#E6E9EF]" aria-hidden="true" />
      <button
        type="button"
        onClick={onManage}
        className="px-2.5 py-1.5 text-xs font-medium text-[#5A6272] transition-colors hover:text-[#14161A]"
        title="管理投资组合"
      >
        管理
      </button>
    </div>
  )
}
