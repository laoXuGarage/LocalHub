/**
 * 本地 UI 预览服务（仅开发用，不参与镜像构建）。
 * 先 `npm run build`，再 `npm run preview:ui`，访问 http://127.0.0.1:4173
 * 用一份内存中的模拟数据响应 /health 与 /api/*，方便在没有 Go 后端时核对视觉。
 */
import { createServer } from 'node:http'
import { readFile, stat } from 'node:fs/promises'
import { extname, join, normalize, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const dist = join(root, 'dist')
const port = Number(process.env.PREVIEW_PORT || 4173)

const now = new Date().toISOString()
const mime = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.json': 'application/json; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
}

function bookmark(id, name, folder, glyph, wan = '', lan = '') {
  return {
    id,
    name,
    lan_url: lan || `http://192.168.1.${20 + id}:8080`,
    wan_url: wan || `https://app${id}.example.com`,
    description: `${name} · 本地服务入口`,
    icon_type: glyph ? 'text' : 'none',
    icon_value: glyph || '',
    icon_url: '',
    has_icon: false,
    enabled: true,
    visibility: 'public',
    effective_visibility: 'public',
    open_mode: 'new_tab',
    docker_container: '',
    folder_path: folder ? [folder] : [],
    sort_order: id,
  }
}

const bookmarks = [
  bookmark(1, 'NAS 管理台', '', '🖥️'),
  bookmark(2, 'Jellyfin', '媒体服务', '🎬'),
  bookmark(3, 'Home Assistant', '', '🏠'),
  bookmark(4, 'qBittorrent', '下载中心', '⬇️'),
  bookmark(5, 'Portainer', '系统工具', '🐳'),
  bookmark(6, 'Immich 相册', '', '📷'),
  bookmark(7, '路由器', '', '📡'),
  bookmark(8, 'Pi-hole', '系统工具', '🛡️'),
  bookmark(9, 'Grafana', '系统工具', '📊'),
  bookmark(10, 'Vaultwarden', '系统工具', '🔐'),
  bookmark(11, 'Nextcloud', '', '☁️'),
  bookmark(12, 'Sonarr', '媒体服务', '📺'),
  bookmark(13, 'Radarr', '媒体服务', '🎞️'),
  bookmark(14, 'Plex', '媒体服务', '▶️'),
  bookmark(15, 'Gitea', '', '🧩'),
  bookmark(16, '笔记', '', '📝'),
]

const sizes = ['large', 'medium', 'medium', 'medium', 'medium', 'small', 'small', 'small', 'small', 'small', 'small', 'small', 'small', 'small', 'small', 'small']
const layout = {
  desktop: bookmarks.map((item, index) => ({ id: item.id, size: sizes[index], position: index })),
  mobile: bookmarks.map((item, index) => ({ id: item.id, size: index === 0 ? 'large' : 'medium', position: index })),
}

const health = {
  status: 'ok',
  version: '0.8.11',
  commit: 'dbf320f',
  build_time: now,
  uptime_seconds: 86400,
  tz: 'Asia/Shanghai',
  database: { status: 'ok', path: '/data/localhub.db', schema_version: 11 },
  data: { path: '/data', allowed_root: '/data', writable: true, last_check: now },
  process: { role: 'app', pid: 1, uid: 1000, gid: 1000, is_root: false },
}

const targets = [
  { key: 'router', label: '路由器', address: 'http://192.168.1.1', enabled: true },
  { key: 'bypass_router', label: '旁路由', address: 'http://192.168.1.2', enabled: true },
  { key: 'nas', label: 'NAS', address: 'http://192.168.1.20:5000', enabled: false },
]
const probeResults = targets.map((t, i) => ({
  key: t.key,
  label: t.label,
  address: t.address,
  enabled: t.enabled,
  status: t.enabled ? (i === 0 ? 'success' : 'http_error') : 'disabled',
  http_status: t.enabled ? (i === 0 ? 200 : 404) : 0,
  latency_ms: i === 0 ? 12 : 0,
  checked_at: now,
}))

const dockerStatus = { status: 'connected', api_version: '1.47', checked_at: now, message: 'Docker Socket 已连接（只读）', read_only: true }
const containers = {
  ...dockerStatus,
  refresh_interval_seconds: 30,
  containers: [
    { id: 'a1b2c3d4e5f6', name: 'jellyfin', image: 'jellyfin/jellyfin:latest', status: 'running', created_at: now, started_at: now, ports: ['8096:8096'] },
    { id: 'b2c3d4e5f6a1', name: 'home-assistant', image: 'ghcr.io/home-assistant/home-assistant:stable', status: 'running', created_at: now, started_at: now, ports: ['8123:8123'] },
    { id: 'c3d4e5f6a1b2', name: 'qbittorrent', image: 'linuxserver/qbittorrent', status: 'running', created_at: now, started_at: now, ports: ['8080:8080'] },
    { id: 'd4e5f6a1b2c3', name: 'pihole', image: 'pihole/pihole:latest', status: 'stopped', created_at: now, ports: [] },
  ],
  counts: { total: 4, running: 3, stopped: 1, error: 0, unknown: 0 },
  skipped: 0,
  truncated: false,
}

const backupRun = {
  id: '20261201030000',
  status: 'success',
  trigger: 'schedule',
  started_at: now,
  finished_at: now,
  file_name: 'localhub-20261201-030000.tar.gz',
  size_bytes: 2_345_678,
  sha256: 'a1b2c3d4e5f6',
  schema_version: 11,
  app_version: '0.8.11',
  remote_status: 'success',
}
const backupOverview = {
  settings: { backup_dir: '/data/backups', retention: 7, schedule_mode: 'daily', schedule_time: '03:00', schedule_weekday: 0, interval_minutes: 1440, updated_at: now },
  directory: { path: '/data/backups', exists: true, writable: true },
  webdav: { enabled: false, url: '', username: '', remote_dir: '/localhub-backups', password_set: false, state: 'disabled', last_test_ok: false, updated_at: now },
  last_run: backupRun,
  next_run_at: now,
  timezone: 'Asia/Shanghai',
  success_count: 12,
  failed_count: 0,
  history_limit: 30,
  backup_format: 'tar.gz',
}

const routes = {
  '/health': () => health,
  '/api/auth/status': () => ({ authenticated: true, role: 'admin', needs_setup: false, username: 'admin', session_expires_at: now }),
  '/api/bookmarks': () => ({ items: bookmarks, total: bookmarks.length, role: 'admin' }),
  '/api/bookmarks/layout': () => layout,
  '/api/network/status': () => ({ targets: probeResults, updated_at: now }),
  '/api/network/targets': () => ({ targets: targets.filter((t) => t.enabled).map((t) => ({ key: t.key, address: t.address })) }),
  '/api/admin/network/targets': () => ({ targets, updated_at: now }),
  '/api/admin/network/results': () => ({ targets: probeResults, updated_at: now }),
  '/api/admin/network/probe': () => ({ id: 'probe-1', status: 'completed', started_at: now, finished_at: now, results: probeResults }),
  '/api/admin/network/probes/probe-1': () => ({ id: 'probe-1', status: 'completed', started_at: now, finished_at: now, results: probeResults }),
  '/api/admin/docker/status': () => dockerStatus,
  '/api/admin/docker/containers': () => containers,
  '/api/admin/docker/bookmark-links': () => ({ links: [] }),
  '/api/admin/backup/overview': () => backupOverview,
  '/api/admin/backup/runs': () => ({ items: [backupRun], total: 1, limit: 30 }),
  '/api/admin/backup/restores': () => ({ items: [], total: 0, limit: 20 }),
  '/api/admin/backup/settings': () => backupOverview.settings,
  '/api/admin/backup/webdav': () => backupOverview.webdav,
  '/api/admin/backup/webdav/test': () => ({ ok: true, state: 'connected', message: '连接成功', tested_at: now }),
  '/api/update/check': () => ({ current: 'v0.8.11', latest: 'v0.8.11', has_update: false, release_url: 'https://github.com/laoXuGarage/LocalHub/releases', offline_package: '', checked_at: now }),
}

function json(res, payload, status = 200) {
  const body = JSON.stringify(payload)
  res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' })
  res.end(body)
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url || '/', `http://${req.headers.host || '127.0.0.1'}`)
  const path = decodeURIComponent(url.pathname)

  if (path.startsWith('/api/') || path === '/health') {
    const exact = routes[path]
    if (exact) return json(res, exact())
    // 拖拽排序等写操作在预览服务里真实生效（内存持久化），刷新后顺序保持，
    // 方便在无 Go 后端时验证「浏览态拖动排序 → 保存布局」链路。
    if (path === '/api/admin/bookmarks/layout' && req.method === 'PUT') {
      const body = await readBody(req)
      if (body && Array.isArray(body.desktop) && Array.isArray(body.mobile)) {
        layout.desktop = body.desktop
        layout.mobile = body.mobile
      }
      return json(res, layout)
    }
    // 其余写操作：回显一个成功对象，避免预览时误报失败
    if (req.method !== 'GET') return json(res, { ok: true, ...((await readBody(req)) || {}) })
    return json(res, { error: 'not_found', message: `预览服务未实现 ${path}` }, 404)
  }

  let relative = path === '/' ? 'index.html' : path.replace(/^\/+/, '')
  const safe = normalize(relative).replace(/^(\.\.(\/|\\|$))+/, '')
  let file = join(dist, safe)
  try {
    const info = await stat(file)
    if (info.isDirectory()) file = join(file, 'index.html')
    const content = await readFile(file)
    res.writeHead(200, { 'Content-Type': mime[extname(file)] || 'application/octet-stream', 'Cache-Control': 'no-cache' })
    res.end(content)
  } catch {
    // SPA 回退
    try {
      const content = await readFile(join(dist, 'index.html'))
      res.writeHead(200, { 'Content-Type': mime['.html'] })
      res.end(content)
    } catch {
      res.writeHead(404)
      res.end('请先执行 npm run build')
    }
  }
})

async function readBody(req) {
  try {
    const chunks = []
    for await (const chunk of req) chunks.push(chunk)
    const raw = Buffer.concat(chunks).toString('utf8')
    return raw ? JSON.parse(raw) : {}
  } catch {
    return {}
  }
}

server.listen(port, '127.0.0.1', () => {
  console.log(`LocalHub UI preview: http://127.0.0.1:${port}`)
})
