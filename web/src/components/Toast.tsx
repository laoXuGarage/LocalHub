import { CloseIcon } from './Icons'

export type ToastTone = 'info' | 'success' | 'error'

export type ToastMessage = {
  id: number
  text: string
  tone: ToastTone
  detail?: string
}

export function Toast({ toast, onClose }: { toast: ToastMessage; onClose: () => void }) {
  return (
    <div className={`toast toast--${toast.tone}${toast.detail ? ' toast--detailed' : ''}`} role="status" aria-live="polite">
      <div className="toast-copy">
        <span>{toast.text}</span>
        {toast.detail && <small>{toast.detail}</small>}
      </div>
      <button type="button" className="toast-close" onClick={onClose} aria-label="关闭提示">
        <CloseIcon size={15} />
      </button>
    </div>
  )
}
