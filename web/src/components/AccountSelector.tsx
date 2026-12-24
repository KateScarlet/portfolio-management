import { ChevronDown } from "lucide-react"
import { Account } from "../types"
import { cn } from "../utils"

interface Props {
  accounts: Account[]
  current: Account | null
  onSelect: (a: Account | null) => void
  onManage: () => void
  className?: string
}

export default function AccountSelector({
  accounts,
  current,
  onSelect,
  onManage,
  className,
}: Props) {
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
            if (e.target.value === "") {
              onSelect(null)
            } else {
              const a = accounts.find((a) => a.id === e.target.value)
              if (a) onSelect(a)
            }
          }}
          aria-label="选择账户"
          className="w-full min-w-0 truncate appearance-none bg-transparent py-1.5 pl-3 pr-7 text-base font-medium text-[#14161A] focus:outline-none sm:text-sm"
        >
          <option value="">全部账户</option>
          {accounts.map((a) => (
            <option key={a.id} value={a.id}>
              {a.managementType === "api" ? "[API] " : ""}
              {a.name}
              {a.broker ? ` (${a.broker})` : ""}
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
        title="管理账户"
      >
        管理
      </button>
    </div>
  )
}
