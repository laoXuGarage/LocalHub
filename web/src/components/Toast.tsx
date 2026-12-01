import { AlertIcon, CheckCircleIcon, CloseIcon, InfoIcon } from './Icons'

export type ToastTone = 'info' | 'success' | 'error'

export type ToastMessage = {
  id: number
  text: string
  tone: ToastTone
  detail?: string
}

const toneIcons = {
  info: InfoIcon,
  success: CheckCircleIcon,
  error: AlertIcon,
}

export function Toast({ toast, onClose }: { toast: ToastMessage; onClose: () => void }) {
  const Icon = toneIcons[toast.tone]
  return (
    <div className={`lh-toast lh-toast--${toast.tone}`} role="status" aria-live="polite" key={toast.id}>
      <span className="lh-toast-icon"><Icon size={17} /></span>
      <div className="lh-toast-copy">
        <span>{toast.text}</span>
        {toast.detail && <small>{toast.detail}</small>}
      </div>
      <button type="button" className="lh-toast-close" onClick={onClose} aria-label="关闭提示">
        <CloseIcon size={14} />
      </button>
    </div>
  )
}
