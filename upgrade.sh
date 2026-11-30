#!/usr/bin/env bash
# LocalHub 一键部署 / 升级脚本（lhup）
#
# 全新安装:
#   sudo bash upgrade.sh                在默认目录建 compose + 数据目录，拉镜像并启动
# 升级:
#   sudo lhup                           按现有 compose 的标签升级（latest 时解析最新 Release）
#   sudo lhup v0.8.5                    锁定到指定版本并升级
#   sudo lhup --offline                 跳过 registry，直接用 GitHub 离线镜像包
#   sudo lhup /path/to/dir              指定部署目录
#
# 环境变量:
#   LOCALHUB_DIR       部署目录，默认 /vol1/1000/docker/compose/LocalHub
#   LOCALHUB_PORT      宿主机端口，默认 11050
#   LOCALHUB_DATA_DIR  数据目录，默认 /vol1/1000/docker/localhub/data
#   PUID / PGID        进程权限，默认 0:0（root）
#   GITHUB_PROXY       GitHub 代理，默认 http://192.168.33.250:7080；置空则直连
#   LOCALHUB_REPO      仓库，默认 laoXuGarage/LocalHub
set -euo pipefail

REPO="${LOCALHUB_REPO:-laoXuGarage/LocalHub}"
PROXY="${GITHUB_PROXY-http://192.168.33.250:7080}"
DIR="${LOCALHUB_DIR:-/vol1/1000/docker/compose/LocalHub}"
PORT="${LOCALHUB_PORT:-11050}"
DATA_DIR="${LOCALHUB_DATA_DIR:-/vol1/1000/docker/localhub/data}"
PUID_V="${PUID:-0}"
PGID_V="${PGID:-0}"

say() { printf '\n==> %s\n' "$*"; }
die() { printf '\n[失败] %s\n' "$*" >&2; exit 1; }
warn() { printf '[警告] %s\n' "$*" >&2; }

for a in "$@"; do
  case "$a" in
    --offline|--no-pull) OFFLINE=1 ;;
    -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
    -*) die "未知参数: $a" ;;
    *)
      if printf '%s' "$a" | grep -Eq '^v?[0-9]+\.[0-9]+(\.[0-9]+)?$'; then
        case "$a" in v*) TARGET_TAG="$a" ;; *) TARGET_TAG="v$a" ;; esac
      else
        DIR="$a"
      fi
      ;;
  esac
done
OFFLINE="${OFFLINE:-0}"
TARGET_TAG="${TARGET_TAG:-}"

[ "$(id -u)" -eq 0 ] || die "请用 root 运行：sudo lhup"
command -v docker >/dev/null 2>&1 || die "未找到 docker"
docker info >/dev/null 2>&1 || die "Docker 未运行或当前用户无权限"
if docker compose version >/dev/null 2>&1; then COMPOSE=(docker compose); else die "需要 docker compose 插件"; fi

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) BUNDLE_ARCH="amd64" ;;
  aarch64|arm64) BUNDLE_ARCH="arm64" ;;
  *) BUNDLE_ARCH="amd64" ;;
esac

# GitHub 访问统一入口：走代理 + 重试
gh() {
  if [ -n "$PROXY" ]; then
    curl -fsSL --connect-timeout 10 --retry 2 -x "$PROXY" "$@"
  else
    curl -fsSL --connect-timeout 10 --retry 2 "$@"
  fi
}

# 用 releases/latest 的 302 解析最新标签，避开 GitHub API 限流
resolve_latest() {
  gh -o /dev/null -w '%{url_effective}' -L "https://github.com/${REPO}/releases/latest" 2>/dev/null \
    | sed -nE 's#.*/tag/([^/]+).*#\1#p'
}

mkdir -p "$DIR" || die "无法创建 $DIR"
cd "$DIR"

if [ -f docker-compose.yml ]; then MODE=upgrade; else MODE=install; fi
COMPOSE_FILE="docker-compose.yml"

read_image() {
  local img=""
  if [ -f .env ]; then
    img="$(grep -E '^LOCALHUB_IMAGE=' .env 2>/dev/null | tail -1 | cut -d= -f2- | tr -d '"' | xargs || true)"
  fi
  if [ -z "$img" ]; then
    img="$(grep -E '^[[:space:]]*image:' "$COMPOSE_FILE" 2>/dev/null | head -1 | sed -E 's/^[[:space:]]*image:[[:space:]]*//' | xargs || true)"
  fi
  case "$img" in
    ''|*'${'*) img="ghcr.io/laoxugarage/localhub:latest" ;;
  esac
  printf '%s' "$img"
}

if [ "$MODE" = upgrade ]; then
  IMAGE="$(read_image)"
  TAG="${IMAGE##*:}"
  if [ -n "$TARGET_TAG" ]; then
    TAG="$TARGET_TAG"
    IMAGE="${IMAGE%:*}:${TAG}"
    if [ -f .env ] && grep -qE '^LOCALHUB_IMAGE=' .env; then
      sed -i -E "s#^(LOCALHUB_IMAGE=.*):[^:]+#\1:${TAG}#" .env
    fi
    if ! grep -qE '^[[:space:]]*image:[[:space:]]*\$\{' "$COMPOSE_FILE"; then
      cp "$COMPOSE_FILE" "$COMPOSE_FILE.bak.$(date +%Y%m%d%H%M%S)"
      sed -i -E "s#^([[:space:]]*image:[[:space:]]*[^:[:space:]]+):[^:[:space:]]+[[:space:]]*#\1:${TAG}#" "$COMPOSE_FILE"
    fi
    say "版本锁定: $TAG"
  fi
  say "升级模式 — $DIR（当前 $TAG）"
else
  TAG="${TARGET_TAG:-}"
  if [ -z "$TAG" ]; then
    TAG="$(resolve_latest)" || true
    [ -n "$TAG" ] || TAG="latest"
  fi
  IMAGE="ghcr.io/laoxugarage/localhub:${TAG}"
  say "全新安装 — $DIR（版本 $TAG，端口 $PORT）"
fi

say "目标镜像: $IMAGE"

RELEASE_TAG="${TAG}"
if [ "$TAG" = "latest" ]; then
  RELEASE_TAG="$(resolve_latest)"
  [ -n "$RELEASE_TAG" ] || die "无法解析最新 Release（代理 $PROXY 可能不通），请显式指定版本：sudo lhup v0.8.5"
  echo "    latest 对应 Release: $RELEASE_TAG"
fi

if [ "$MODE" = install ]; then
  say "检查端口 $PORT"
  if command -v ss >/dev/null 2>&1 && ss -ltn | awk 'NR>1{print $4}' | grep -qE "[:.]${PORT}$"; then
    die "端口 $PORT 已被占用；用 LOCALHUB_PORT=xxxx sudo lhup 换端口"
  fi
  mkdir -p "$DATA_DIR"
  DOCKER_GID="$(stat -c '%g' /var/run/docker.sock 2>/dev/null || echo 999)"
  cat > "$COMPOSE_FILE" <<EOF
services:
  localhub:
    image: ${IMAGE}
    container_name: localhub
    restart: unless-stopped
    user: "0:0"
    ports:
      - "${PORT}:11050"
    environment:
      PUID: "${PUID_V}"
      PGID: "${PGID_V}"
      ALLOW_ROOT: "1"
      TZ: "Asia/Shanghai"
      LOCALHUB_DATA_DIR: "/data"
      LOCALHUB_HTTP_ADDR: "0.0.0.0"
      LOCALHUB_HTTP_PORT: "11050"
      LOCALHUB_ADMIN_USERNAME: "admin"
      LOCALHUB_ADMIN_PASSWORD: "admin"
      LOCALHUB_LOG_LEVEL: "info"
      LOCALHUB_SESSION_TTL: "2160h"
      LOCALHUB_COOKIE_SECURE: "0"
      LOCALHUB_TRUST_PROXY: "0"
      LOCALHUB_DOCKER_API_URL: "unix:///var/run/docker.sock"
      LOCALHUB_DOCKER_GID: "${DOCKER_GID}"
      LOCALHUB_DOCKER_TIMEOUT: "3s"
      LOCALHUB_DOCKER_REFRESH_INTERVAL: "30s"
    group_add:
      - "${DOCKER_GID}"
    volumes:
      - "${DATA_DIR}:/data"
      - /var/run/docker.sock:/var/run/docker.sock:ro
    security_opt:
      - no-new-privileges:true
    healthcheck:
      test: ["CMD", "/localhub", "--healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 15s

networks:
  default:
    driver: bridge
EOF
  "${COMPOSE[@]}" -f "$COMPOSE_FILE" config >/dev/null || die "生成的 compose 校验失败"
  say "已生成 $DIR/docker-compose.yml，数据目录 $DATA_DIR"
fi

pull_ok=0
if [ "$OFFLINE" -eq 0 ]; then
  say "尝试 docker compose pull"
  if "${COMPOSE[@]}" -f "$COMPOSE_FILE" pull; then pull_ok=1; else warn "registry 拉取失败，回退 GitHub 离线镜像包"; fi
fi

if [ "$pull_ok" -eq 0 ]; then
  BUNDLE="localhub-${RELEASE_TAG}-${BUNDLE_ARCH}.tar"
  URL="https://github.com/${REPO}/releases/download/${RELEASE_TAG}/${BUNDLE}"
  TMP="/tmp/${BUNDLE}"
  say "下载 $URL"
  gh -o "$TMP" "$URL" || die "下载失败；可手动：curl -fL -x $PROXY -o $TMP $URL"
  say "导入镜像 $(du -h "$TMP" | cut -f1)"
  docker load -i "$TMP" | tee /tmp/.lhup-load.log
  LOADED="$(sed -n 's/^Loaded image: //p' /tmp/.lhup-load.log | head -1)"
  if [ -n "$LOADED" ] && [ "$LOADED" != "$IMAGE" ]; then
    echo "    对齐标签: $LOADED -> $IMAGE"
    docker tag "$LOADED" "$IMAGE"
  fi
  rm -f "$TMP"
fi

say "重建容器"
"${COMPOSE[@]}" -f "$COMPOSE_FILE" up -d

MAP="$(grep -E '^[[:space:]]*-.*[0-9]+:[0-9]+' "$COMPOSE_FILE" | head -1 | grep -oE '[0-9]+:[0-9]+' | head -1)"
if [ -n "${MAP:-}" ]; then
  CTR_PORT="${MAP##*:}"
  [ "$CTR_PORT" = "11050" ] || warn "端口映射是 $MAP，但镜像内部固定监听 11050；请改成 \"<宿主机端口>:11050\""
fi

say "等待健康检查（最多 60 秒）"
healthy=0
for _ in $(seq 1 30); do
  s="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' localhub 2>/dev/null || true)"
  [ "$s" = healthy ] && { healthy=1; break; }
  sleep 2
done
if [ "$healthy" -ne 1 ]; then
  "${COMPOSE[@]}" -f "$COMPOSE_FILE" logs --tail=60 localhub || true
  die "未在 60 秒内变为 healthy"
fi

HOST_PORT="${MAP%%:*}"
if curl -fsS --noproxy '*' -m 5 "http://127.0.0.1:${HOST_PORT}/health" >/dev/null 2>&1; then
  echo "    端口 $HOST_PORT 响应正常"
else
  warn "127.0.0.1:${HOST_PORT} 无响应，检查端口映射与防火墙"
fi

say "完成"
docker inspect localhub --format '    镜像: {{.Config.Image}}  版本: {{index .Config.Labels "org.opencontainers.image.version"}}' 2>/dev/null || true
printf '    访问: http://%s:%s\n' "$(hostname -I 2>/dev/null | awk '{print $1}')" "$HOST_PORT"
[ "$MODE" = install ] && printf '    账号: admin / admin（首次登录后请修改）\n'
