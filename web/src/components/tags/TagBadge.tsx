import { X } from "lucide-react"
import type { Tag } from "../../types"
import { cn } from "../../utils"

interface TagBadgeProps {
  tag: Tag
  showGroup?: boolean
  size?: "xs" | "sm"
  active?: boolean
  onClick?: () => void
  onRemove?: () => void
  title?: string
}

export default function TagBadge({
  tag,
  showGroup = false,
  size = "xs",
  active = false,
  onClick,
  onRemove,
  title,
}: TagBadgeProps) {
  const label = showGroup && tag.groupName ? `${tag.groupName}:${tag.name}` : tag.name
  const color = tag.color || "#4F46E5"

  const baseClass = cn(
    "inline-flex max-w-full shrink-0 items-center gap-1 whitespace-nowrap rounded-full border font-medium transition-colors",
    size === "xs" ? "px-1.5 py-0.5 text-[10px] leading-tight" : "px-2.5 py-1 text-xs leading-tight",
    active
      ? "border-[#14161A] bg-[#14161A] text-white"
      : "border-[#E6E9EF] bg-[#FAFBFD] text-[#374151]",
    onClick && !active && "hover:border-[#BFC6D2] hover:bg-white hover:text-[#14161A]"
  )

  const content = (
    <>
      <span
        className={cn(
          "shrink-0 rounded-full ring-1 ring-black/10",
          size === "xs" ? "h-1.5 w-1.5" : "h-2 w-2"
        )}
        style={{ backgroundColor: color }}
        aria-hidden="true"
      />
      <span className="truncate">{label}</span>
    </>
  )

  if (onClick && !onRemove) {
    return (
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation()
          onClick()
        }}
        title={title || (tag.groupName ? `${tag.groupName} / ${tag.name}` : tag.name)}
        aria-pressed={active}
        className={baseClass}
      >
        {content}
      </button>
    )
  }

  return (
    <span
      className={baseClass}
      title={title || (tag.groupName ? `${tag.groupName} / ${tag.name}` : tag.name)}
    >
      {content}
      {onRemove && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation()
            onRemove()
          }}
          aria-label={`移除标签 ${label}`}
          className={cn(
            "ml-0.5 rounded-full p-0.5 transition-colors",
            active ? "hover:bg-white/20" : "hover:bg-[#E6E9EF]"
          )}
        >
          <X className="h-2.5 w-2.5" />
        </button>
      )}
    </span>
  )
}
