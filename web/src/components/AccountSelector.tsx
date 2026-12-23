import { ChevronDown } from "lucide-react"
import { Account } from "../types"

interface Props {
  accounts: Account[]
  current: Account | null
  onSelect: (a: Account | null) => void
  onManage: () => void
}

export default function AccountSelector({ accounts, current, onSelect, onManage }: Props) {
  return (
    <div className="inline-flex items-center rounded-xl border border-[#DCE0E8] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.03)] transition-colors hover:border-[#BFC6D2]">
      <div className="relative flex items-center">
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
          className="appearance-none bg-transparent py-1.5 pl-3 pr-7 text-sm font-medium text-[#14161A] focus:outline-none"
        >
          <option value="">全部账户</option>
          {accounts.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
              {a.broker ? ` (${a.broker})` : ""}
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
        title="管理账户"
      >
        管理
      </button>
    </div>
  )
}
