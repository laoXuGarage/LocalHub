import { useEffect } from 'react'
import { AlertIcon, InfoIcon } from './Icons'

export type ConfirmRequest = {
  title: string
  message: string
  confirmLabel: string
  tone?: 'danger' | 'normal'
  onConfirm: () => void
}

export function ConfirmDialog({ request, onCancel }: { request: ConfirmRequest; onCancel: () => void }) {
  const danger = request.tone === 'danger'
  const Icon = danger ? AlertIcon : InfoIcon

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onCancel()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onCancel])

  return (
    <div className="lh-confirm-layer" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onCancel()}>
      <div className="lh-confirm" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title" aria-describedby="confirm-desc">
        <span className="lh-confirm-icon"><Icon size={21} /></span>
        <h2 className="lh-confirm-title" id="confirm-title">{request.title}</h2>
        <p className="lh-confirm-desc" id="confirm-desc">{request.message}</p>
        <footer className="lh-confirm-actions">
          <button type="button" className="quiet-button" onClick={onCancel}>取消</button>
          <button
            type="button"
            className={`primary-button${danger ? ' danger-button' : ''}`}
            onClick={() => {
              request.onConfirm()
              onCancel()
            }}
          >
            {request.confirmLabel}
          </button>
        </footer>
      </div>
    </div>
  )
}
