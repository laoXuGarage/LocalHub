import { useEffect, useState } from 'react'
import type { DraftBookmark } from '../editor'
import { folderSizeLabels, folderSizeOrder, type FolderSize } from '../folders'
import { BookmarkIcon } from './BookmarkIcon'
import { CloseIcon, FolderIcon } from './Icons'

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

/** 编辑态的文件夹管理：改名、iTab 五档布局、移出成员、解散。 */
export function FolderDialog({ name, bookmarks, size, onRename, onSizeChange, onRemove, onDissolve, onClose }: Props) {
  const [draft, setDraft] = useState(name)

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onClose])

  const submit = () => {
    const next = draft.trim()
    if (!next || next === name) {
      onClose()
      return
    }
    onRename(next)
  }

  return (
    <div className="lh-dialog-layer" role="presentation" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="lh-dialog" role="dialog" aria-modal="true" aria-label={`管理文件夹 ${name}`}>
        <header className="lh-dialog-head">
          <div>
            <span className="lh-dialog-kicker">FOLDER</span>
            <h3>文件夹设置</h3>
          </div>
          <button type="button" className="sheet-close" onClick={onClose} aria-label="关闭">
            <CloseIcon size={17} />
          </button>
        </header>

        <div className="lh-dialog-body">
          <label className="lh-dialog-field">
            <span>名称</span>
            <input
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              onKeyDown={(event) => { if (event.key === 'Enter') submit() }}
              maxLength={32}
              autoFocus
            />
          </label>

          <div className="lh-dialog-field">
            <span>布局 · 选择文件夹占几格（iTab 五档，不会自动放大）</span>
            <div className="lh-dialog-sizes" role="group" aria-label="文件夹布局">
              {folderSizeOrder.map((item) => (
                <button
                  key={item}
                  type="button"
                  className={`lh-dialog-size${size === item ? ' is-active' : ''}`}
                  aria-pressed={size === item}
                  title={`${folderSizeLabels[item]} 布局`}
                  onClick={() => onSizeChange(item)}
                >
                  <span className={`lh-layout-glyph lh-layout-glyph--${item.replace('x', '-')}`} aria-hidden="true" />
                  {folderSizeLabels[item]}
                </button>
              ))}
            </div>
          </div>

          <div className="lh-dialog-field">
            <span>文件夹里的图标 · {bookmarks.length}（首页只显示前 {Math.max(0, Math.min(bookmarks.length, size === '4x2' ? 7 : size === '2x1' || size === '1x2' ? 2 : 3))} 个，其余点开可见）</span>
            <div className="lh-dialog-members">
              {bookmarks.map((bookmark) => (
                <div className="lh-dialog-member" key={bookmark.key || bookmark.id}>
                  <BookmarkIcon bookmark={bookmark} compact />
                  <span className="lh-dialog-member-name" title={bookmark.name}>{bookmark.name}</span>
                  <button type="button" className="lh-dialog-remove" onClick={() => onRemove(bookmark)} title="移回一级菜单">
                    移出
                  </button>
                </div>
              ))}
            </div>
          </div>
        </div>

        <footer className="lh-dialog-foot">
          <button type="button" className="quiet-button danger-text" onClick={onDissolve}>
            <FolderIcon size={15} />
            解散文件夹
          </button>
          <div className="lh-dialog-actions">
            <button type="button" className="quiet-button" onClick={onClose}>取消</button>
            <button type="button" className="primary-button" onClick={submit}>保存</button>
          </div>
        </footer>
      </div>
    </div>
  )
}
