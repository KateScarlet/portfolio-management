import { useEffect, type ReactNode } from "react"
import { createPortal } from "react-dom"
import { X } from "lucide-react"
import { cn } from "../../utils"
import { BTN_ICON } from "./styles"

interface ModalProps {
  children: ReactNode
  onClose: () => void
  closeDisabled?: boolean
  titleId?: string
  maxWidthClass?: string
  panelClassName?: string
  backdropAlign?: "center" | "responsive"
  escapeEnabled?: boolean
  lockScroll?: boolean
  zIndexClass?: string
}

let activeScrollLocks = 0
let savedBodyOverflow = ""

export function Modal({
  children,
  onClose,
  closeDisabled = false,
  titleId,
  maxWidthClass = "max-w-lg",
  panelClassName,
  backdropAlign = "center",
  escapeEnabled = true,
  lockScroll = true,
  zIndexClass = "z-50",
}: ModalProps) {
  useEffect(() => {
    if (!escapeEnabled) return
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !closeDisabled) onClose()
    }
    document.addEventListener("keydown", handleKeyDown)
    return () => document.removeEventListener("keydown", handleKeyDown)
  }, [escapeEnabled, closeDisabled, onClose])

  useEffect(() => {
    if (!lockScroll) return
    if (activeScrollLocks === 0) {
      savedBodyOverflow = document.body.style.overflow
      document.body.style.overflow = "hidden"
    }
    activeScrollLocks += 1
    return () => {
      activeScrollLocks -= 1
      if (activeScrollLocks === 0) {
        document.body.style.overflow = savedBodyOverflow
      }
    }
  }, [lockScroll])

  const content = (
    <div
      className={cn(
        "fixed inset-0 flex justify-center bg-[#0F172A]/40 backdrop-blur-[3px] animate-backdrop-in",
        zIndexClass,
        backdropAlign === "responsive" ? "items-end p-0 sm:items-center sm:p-4" : "items-center p-4"
      )}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !closeDisabled) onClose()
      }}
    >
      <section
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={cn(
          "flex w-full flex-col overflow-hidden bg-white ring-1 ring-black/[0.06] shadow-[0_24px_60px_-12px_rgba(15,23,42,0.22)]",
          backdropAlign === "responsive"
            ? "max-h-[92dvh] rounded-t-3xl animate-sheet-in sm:max-h-[90vh] sm:rounded-2xl"
            : "max-h-[90vh] rounded-2xl animate-modal-in",
          maxWidthClass,
          panelClassName
        )}
      >
        {backdropAlign === "responsive" && (
          <div
            aria-hidden="true"
            className="mx-auto mt-2.5 mb-0.5 h-1 w-10 shrink-0 rounded-full bg-[#DCE0E8] sm:hidden"
          />
        )}
        {children}
      </section>
    </div>
  )

  return typeof document !== "undefined" ? createPortal(content, document.body) : content
}

interface ModalHeaderProps {
  title: ReactNode
  subtitle?: ReactNode
  titleId?: string
  icon?: ReactNode
  iconClassName?: string
  onClose?: () => void
  closeDisabled?: boolean
  closeLabel?: string
}

export function ModalHeader({
  title,
  subtitle,
  titleId,
  icon,
  iconClassName = "bg-[#F1F3F6] text-[#14161A]",
  onClose,
  closeDisabled = false,
  closeLabel = "关闭",
}: ModalHeaderProps) {
  return (
    <header className="flex shrink-0 items-start justify-between border-b border-[#EEF0F4] bg-white px-4 py-3.5 sm:px-6 sm:py-4.5">
      <div className="flex min-w-0 items-start gap-3">
        {icon && (
          <div
            className={cn(
              "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl",
              iconClassName
            )}
          >
            {icon}
          </div>
        )}
        <div className="min-w-0">
          <h2 id={titleId} className="text-base font-semibold tracking-tight text-[#14161A]">
            {title}
          </h2>
          {subtitle && <p className="mt-0.5 text-xs leading-5 text-[#767E8F]">{subtitle}</p>}
        </div>
      </div>
      {onClose && (
        <button
          type="button"
          onClick={onClose}
          disabled={closeDisabled}
          aria-label={closeLabel}
          className={cn(BTN_ICON, "-mr-1.5 ml-3 shrink-0")}
        >
          <X className="h-4.5 w-4.5" />
        </button>
      )}
    </header>
  )
}

export function ModalFooter({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <footer
      className={cn(
        "flex shrink-0 items-center justify-end gap-2.5 border-t border-[#EEF0F4] bg-[#FAFBFD] px-4 py-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] sm:px-6 sm:py-3.5 sm:pb-3.5",
        className
      )}
    >
      {children}
    </footer>
  )
}
