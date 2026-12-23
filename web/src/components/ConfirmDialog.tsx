import { useId } from "react"
import { AlertTriangle } from "lucide-react"
import { Modal, ModalFooter, ModalHeader } from "./ui/Modal"
import { BTN_DANGER, BTN_GHOST } from "./ui/styles"

interface ConfirmDialogProps {
  title: string
  message: string
  onConfirm: () => void
  onCancel: () => void
}

export default function ConfirmDialog({ title, message, onConfirm, onCancel }: ConfirmDialogProps) {
  const titleId = useId()
  return (
    <Modal onClose={onCancel} titleId={titleId} maxWidthClass="max-w-sm" zIndexClass="z-55">
      <ModalHeader
        title={title}
        titleId={titleId}
        icon={<AlertTriangle className="h-5 w-5" />}
        iconClassName="bg-red-50 text-red-600"
      />
      <div className="px-4 py-4 sm:px-6">
        <p className="text-sm leading-6 text-[#5A6272]">{message}</p>
      </div>
      <ModalFooter>
        <button type="button" onClick={onCancel} className={`${BTN_GHOST} flex-1 sm:flex-none`}>
          取消
        </button>
        <button type="button" onClick={onConfirm} className={`${BTN_DANGER} flex-1 sm:flex-none`}>
          确认
        </button>
      </ModalFooter>
    </Modal>
  )
}
