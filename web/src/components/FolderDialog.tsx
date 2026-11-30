import { useState } from 'react'
import type { DraftBookmark } from '../editor'
import type { FolderSize } from '../folders'
import { folderSizeLabels, folderSizeOrder } from '../folders'
import { hueFor } from '../lib'
import { BookmarkIcon } from './BookmarkIcon'
import { CloseIcon } from './Icons'

type Props = {
  name: string
  bookmarks: DraftBookmark[]
  size: FolderSize
  onRename: (next: string) => void
  onSizeChange: (size: FolderSize) => void
  onRemove: (bookmark: DraftBookmark) => void
  onDissolve: () => void
  onClose: () => void
}

/** 编辑模式下的文件夹管理：改名、调大小、把图标移回一级菜单、解散。 */
export function FolderDialog({ name, bookmarks, size, onRename, onSizeChange, onRemove, onDissolve, onClose }: Props) {
  const [draft, setDraft] = useState(name)

  const submit = () => {
    const next = draft.trim()
    if (!next || next === name) {
      onClose()
      return
    }
    onRename(next)
  }

  return (
    <div className="folder-dialog" role="dialog" aria-modal="true" aria-label={`管理文件夹 ${name}`}>
      <div className="folder-dialog-card">
        <header>
          <div>
            <span className="folder-dialog-kicker">FOLDER</span>
            <h3>文件夹设置</h3>
          </div>
          <button type="button" className="icon-button" onClick={onClose} aria-label="关闭">
            <CloseIcon size={18} />
          </button>
        </header>

        <label className="folder-dialog-field">
          <span>名称</span>
          <input
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter') submit()
            }}
            maxLength={32}
            autoFocus
          />
        </label>

        <div className="folder-dialog-field">
          <span>窗口大小</span>
          <div className="folder-dialog-sizes" role="group" aria-label="文件夹窗口大小">
            {folderSizeOrder.map((item) => (
              <button
                key={item}
                type="button"
                className={`folder-dialog-size${size === item ? ' is-active' : ''}`}
                aria-pressed={size === item}
                onClick={() => onSizeChange(item)}
              >
                {folderSizeLabels[item]}
              </button>
            ))}
          </div>
        </div>

        <div className="folder-dialog-members">
          <span className="folder-dialog-label">文件夹里的图标</span>
          <div className="folder-dialog-member-grid">
            {bookmarks.map((bookmark) => (
              <div className="folder-dialog-member" key={bookmark.id}>
                <span
                  className="folder-mini"
                  style={{ '--card-hue': String(hueFor(bookmark.id || 0)) } as React.CSSProperties}
                >
                  <BookmarkIcon bookmark={bookmark} compact />
                </span>
                <span className="folder-dialog-member-name" title={bookmark.name}>
                  {bookmark.name}
                </span>
                <button type="button" className="folder-dialog-remove" onClick={() => onRemove(bookmark)} title="移回一级菜单">
                  移出
                </button>
              </div>
            ))}
          </div>
        </div>

        <footer>
          <button type="button" className="quiet-button folder-dialog-dissolve" onClick={onDissolve}>
            解散文件夹
          </button>
          <div className="folder-dialog-actions">
            <button type="button" className="quiet-button" onClick={onClose}>
              取消
            </button>
            <button type="button" className="primary-button" onClick={submit}>
              保存
            </button>
          </div>
        </footer>
      </div>
    </div>
  )
}
