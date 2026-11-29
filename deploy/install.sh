#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "请使用 root 运行：sudo bash $0"
  exit 1
fi

BUNDLE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IMAGE_DIR="${LOCALHUB_IMAGE_DIR:-$BUNDLE_DIR/images}"
APP_DIR="${LOCALHUB_APP_DIR:-/vol1/1000/docker/localhub}"
COMPOSE_DIR="${LOCALHUB_COMPOSE_DIR:-/vol1/1000/docker/compose/localhub}"
PORT="${LOCALHUB_PORT:-11020}"
PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
LOCALHUB_TZ="${LOCALHUB_TZ:-Asia/Shanghai}"

say() { printf '\n==> %s\n' "$*"; }
die() { printf '\n[失败] %s\n' "$*" >&2; exit 1; }

case "$PORT" in
  ''|*[!0-9]*) die "LOCALHUB_PORT 必须是数字" ;;
esac
if [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  die "LOCALHUB_PORT 超出 1-65535"
fi
case "$PUID" in
  ''|*[!0-9]*) die "PUID 必须是数字" ;;
esac
case "$PGID" in
  ''|*[!0-9]*) die "PGID 必须是数字" ;;
esac
if [ "$PUID" -eq 0 ]; then
  die "LocalHub 禁止 PUID=0；请使用飞牛普通用户，通常为 1000"
fi

[ -f "$IMAGE_DIR/localhub-__VERSION__-amd64.tar" ] || die "缺少 LocalHub 离线镜像；请把镜像放入 $IMAGE_DIR 或设置 LOCALHUB_IMAGE_DIR"
[ -f "$IMAGE_DIR/wollomatic-socket-proxy-1.14.0-amd64.tar" ] || die "缺少 Socket Proxy 离线镜像；请把镜像放入 $IMAGE_DIR 或设置 LOCALHUB_IMAGE_DIR"
[ -f "$BUNDLE_DIR/docker-compose.yml" ] || die "缺少 docker-compose.yml"

say "检查 Docker"
command -v docker >/dev/null 2>&1 || die "未找到 docker 命令"
docker info >/dev/null 2>&1 || die "Docker 未运行或当前用户无权限"

if docker compose version >/dev/null 2>&1; then
  COMPOSE=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE=(docker-compose)
else
  die "未找到 docker compose / docker-compose"
fi

say "检查离线包完整性"
if [ -f "$BUNDLE_DIR/SHA256SUMS" ]; then
  (cd "$BUNDLE_DIR" && sha256sum -c SHA256SUMS)
fi
if [ -f "$IMAGE_DIR/SHA256SUMS" ]; then
  (cd "$IMAGE_DIR" && sha256sum -c SHA256SUMS)
fi

say "检查端口 $PORT"
if command -v ss >/dev/null 2>&1; then
  if ss -ltn | awk 'NR > 1 {print $4}' | grep -qE "[:.]${PORT}$"; then
    die "端口 $PORT 已被占用；修改 LOCALHUB_PORT 后重试"
  fi
fi

if [ -e "$COMPOSE_DIR/.env" ] && [ "${FORCE:-0}" != "1" ]; then
  die "$COMPOSE_DIR/.env 已存在。为避免覆盖现有配置，脚本退出；确认要覆盖时使用 FORCE=1"
fi

say "创建目录"
mkdir -p "$APP_DIR/data" "$COMPOSE_DIR"

say "加载离线镜像"
docker load -i "$IMAGE_DIR/localhub-__VERSION__-amd64.tar"
docker load -i "$IMAGE_DIR/wollomatic-socket-proxy-1.14.0-amd64.tar"
docker image inspect localhub:__VERSION__ >/dev/null || die "LocalHub 镜像加载后不存在 localhub:__VERSION__"
docker image inspect wollomatic/socket-proxy:1.14.0 >/dev/null || die "Socket Proxy 镜像加载失败"

say "生成 Compose 配置"
if [ -e "$COMPOSE_DIR/.env" ]; then
  cp "$COMPOSE_DIR/.env" "$COMPOSE_DIR/.env.bak.$(date +%Y%m%d%H%M%S)"
fi
cp "$BUNDLE_DIR/docker-compose.yml" "$COMPOSE_DIR/docker-compose.yml"

ADMIN_PASSWORD="${LOCALHUB_ADMIN_PASSWORD:-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')}"
PASS_BYTES="$(printf '%s' "$ADMIN_PASSWORD" | wc -c | tr -d ' ')"
if [ "$PASS_BYTES" -lt 12 ] || [ "$PASS_BYTES" -gt 72 ]; then
  die "LOCALHUB_ADMIN_PASSWORD 必须是 12-72 字节"
fi
if printf '%s' "$ADMIN_PASSWORD" | grep -q $'\n'; then
  die "LOCALHUB_ADMIN_PASSWORD 不能包含换行"
fi
case "$ADMIN_PASSWORD" in
  *"'"*) die "LOCALHUB_ADMIN_PASSWORD 不能包含单引号；请换一个密码" ;;
  *$'\r'*) die "LOCALHUB_ADMIN_PASSWORD 不能包含回车" ;;
esac

DOCKER_GID="$(stat -c '%g' /var/run/docker.sock 2>/dev/null || true)"
case "$DOCKER_GID" in
  ''|*[!0-9]*) die "无法读取 /var/run/docker.sock 的组号" ;;
esac

cat > "$COMPOSE_DIR/.env" <<EOF
LOCALHUB_IMAGE=localhub:__VERSION__
LOCALHUB_PORT=${PORT}
LOCALHUB_DATA_DIR=${APP_DIR}/data

PUID=${PUID}
PGID=${PGID}
LOCALHUB_TZ=${LOCALHUB_TZ}

LOCALHUB_LOG_LEVEL=info
LOCALHUB_ADMIN_USERNAME=admin
LOCALHUB_ADMIN_PASSWORD='${ADMIN_PASSWORD}'

LOCALHUB_SESSION_TTL=12h
LOCALHUB_COOKIE_SECURE=0
LOCALHUB_TRUST_PROXY=0
LOCALHUB_LOGIN_MAX_FAILURES=5
LOCALHUB_LOGIN_WINDOW=15m
LOCALHUB_LOGIN_LOCKOUT=15m

LOCALHUB_DOCKER_API_URL=http://docker-socket-proxy:2375
LOCALHUB_DOCKER_TIMEOUT=3s
LOCALHUB_DOCKER_REFRESH_INTERVAL=30s
LOCALHUB_DOCKER_GID=${DOCKER_GID}
LOCALHUB_DOCKER_PROXY_IMAGE=wollomatic/socket-proxy:1.14.0
LOCALHUB_DOCKER_PROXY_CONTAINER=localhub-docker-socket-proxy
LOCALHUB_DOCKER_PROXY_ALLOWFROM=localhub
EOF
chmod 600 "$COMPOSE_DIR/.env"

cd "$COMPOSE_DIR"
"${COMPOSE[@]}" config >/dev/null

say "启动服务"
"${COMPOSE[@]}" up -d

say "等待健康检查"
healthy=0
for _ in $(seq 1 60); do
  status="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' localhub 2>/dev/null || true)"
  if [ "$status" = "healthy" ]; then
    healthy=1
    break
  fi
  sleep 1
done
if [ "$healthy" -ne 1 ]; then
  "${COMPOSE[@]}" logs --tail=80 localhub docker-socket-proxy || true
  die "服务未在 60 秒内变为 healthy"
fi

say "验证数据目录写权限"
if ! docker exec --user "${PUID}:${PGID}" localhub /localhub --selftest; then
  echo "[警告] selftest 未通过，请检查 PUID/PGID 与数据目录权限" >&2
fi

NAS_IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
[ -n "$NAS_IP" ] || NAS_IP="<飞牛IP>"

say "部署完成"
printf '访问地址: http://%s:%s\n' "$NAS_IP" "$PORT"
printf '管理员:   admin\n'
printf '初始密码: %s\n' "$ADMIN_PASSWORD"
printf '数据目录: %s\n' "$APP_DIR/data"
printf 'Compose:  %s\n\n' "$COMPOSE_DIR"
printf '首次登录成功后，建议删除 .env 中的 LOCALHUB_ADMIN_PASSWORD 并重建容器：\n'
printf '  sed -i "/^LOCALHUB_ADMIN_PASSWORD=/d" %s/.env\n' "$COMPOSE_DIR"
printf '  cd %s && %s up -d\n' "$COMPOSE_DIR" "${COMPOSE[*]}"
printf '\nDocker 状态若显示 permission_denied，检查 LOCALHUB_DOCKER_GID=%s 是否与 socket 组号一致。\n' "$DOCKER_GID"
