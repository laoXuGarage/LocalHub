import type { LayoutDevice } from '../types'
import { EyeIcon, PlusIcon, RedoIcon, SaveIcon, UndoIcon } from './Icons'

type Props = {
  device: LayoutDevice
  onDeviceChange: (device: LayoutDevice) => void
  dirty: boolean
  preview: boolean
  canUndo: boolean
  canRedo: boolean
  saving: boolean
  onAdd: () => void
  onUndo: () => void
  onRedo: () => void
  onPreview: () => void
  onCancel: () => void
  onSave: () => void
}

/** 编辑态底部浮动 Dock：新增 / 撤销重做 / 设备 / 预览 / 保存。 */
export function EditToolbar({
  device,
  onDeviceChange,
  dirty,
  preview,
  canUndo,
  canRedo,
  saving,
  onAdd,
  onUndo,
  onRedo,
  onPreview,
  onCancel,
  onSave,
}: Props) {
  return (
    <div className="lh-dock" role="toolbar" aria-label="首页编辑工具栏">
      <div className="lh-dock-group">
        {!preview && (
          <button type="button" className="lh-dock-btn is-active" onClick={onAdd} title="新增书签">
            <PlusIcon size={16} />
            <span>新增</span>
          </button>
        )}
        <button type="button" className="lh-dock-btn lh-dock-btn--icon" onClick={onUndo} disabled={!canUndo || saving} title="撤销" aria-label="撤销">
          <UndoIcon size={16} />
        </button>
        <button type="button" className="lh-dock-btn lh-dock-btn--icon" onClick={onRedo} disabled={!canRedo || saving} title="重做" aria-label="重做">
          <RedoIcon size={16} />
        </button>
      </div>

      <span className="lh-dock-divider" aria-hidden="true" />

      <div className="lh-dock-mode" role="group" aria-label="编辑布局设备">
        <button type="button" className={device === 'desktop' ? 'is-active' : ''} aria-pressed={device === 'desktop'} onClick={() => onDeviceChange('desktop')}>
          桌面
        </button>
        <button type="button" className={device === 'mobile' ? 'is-active' : ''} aria-pressed={device === 'mobile'} onClick={() => onDeviceChange('mobile')}>
          移动
        </button>
      </div>

      <div className="lh-dock-group lh-dock-group--grow">
        <span className={`lh-dock-status${dirty ? ' is-dirty' : ''}`} aria-live="polite">
          {preview ? '预览中 · 未写入正式数据' : dirty ? '有未保存修改' : '当前为已保存布局'}
        </span>
      </div>

      <div className="lh-dock-group">
        <button type="button" className={`lh-dock-btn${preview ? ' is-active' : ''}`} onClick={onPreview} disabled={saving} title="预览首页">
          <EyeIcon size={16} />
          <span>{preview ? '返回编辑' : '预览'}</span>
        </button>
        <button type="button" className="lh-dock-btn" onClick={onCancel} disabled={saving}>取消</button>
        <button type="button" className="lh-dock-primary" onClick={onSave} disabled={saving}>
          <SaveIcon size={16} />
          {saving ? '保存中…' : '保存'}
        </button>
      </div>
    </div>
  )
}
