# LocalHub __VERSION__ 离线部署包（amd64）

本包只包含 Compose、环境样例、安装脚本和校验文件，**不包含镜像文件**。两个镜像作为独立发布文件单独下载，避免离线包体积过大。

离线部署不需要安装 Go/Node，也不需要访问 GitHub 或 Docker Hub。

## 发布文件

发布目录应包含以下 4 个文件：

```text
LocalHub-offline-__VERSION__-amd64-deploy.tar.gz
localhub-__VERSION__-amd64.tar
wollomatic-socket-proxy-1.14.0-amd64.tar
SHA256SUMS
```

镜像：

- `localhub:__VERSION__`，amd64，静态二进制 + distroless 根文件系统
- `wollomatic/socket-proxy:1.14.0`，amd64，用于只读访问 Docker API

在线环境也可以直接从 GHCR 拉取 LocalHub：

```bash
docker pull ghcr.io/laoxugarage/localhub:__VERSION__
docker tag ghcr.io/laoxugarage/localhub:__VERSION__ localhub:__VERSION__
```

离线部署仍使用发布附件中的 `localhub-__VERSION__-amd64.tar`。

本包解压后：

```text
LocalHub-offline-__VERSION__-amd64/
├── images/
│   └── SHA256SUMS
├── docker-compose.yml
├── .env.example
├── install.sh
├── SHA256SUMS
└── README.md
```

## 一键安装

把 4 个发布文件上传到飞牛的同一目录，例如 `/tmp/localhub-release`：

```bash
cd /tmp/localhub-release
sha256sum -c SHA256SUMS

tar -xzf LocalHub-offline-__VERSION__-amd64-deploy.tar.gz
cd LocalHub-offline-__VERSION__-amd64

mkdir -p images
mv ../localhub-__VERSION__-amd64.tar ../wollomatic-socket-proxy-1.14.0-amd64.tar images/

sudo bash install.sh
```

镜像不在 `images/` 下时，用 `LOCALHUB_IMAGE_DIR` 指向镜像所在目录：

```bash
sudo LOCALHUB_IMAGE_DIR=/path/to/images bash install.sh
```

脚本会：

1. 校验部署包与镜像；
2. 执行 `docker load`；
3. 创建 `/vol1/1000/docker/localhub/data`；
4. 创建 `/vol1/1000/docker/compose/localhub`；
5. 自动读取 `/var/run/docker.sock` 的 GID；
6. 生成 `.env` 并启动；
7. 等待 `healthy`，执行 `--selftest`；
8. 打印访问地址和初始管理员密码。

默认参数：

| 项目 | 默认值 |
|---|---|
| 宿主机端口 | `11020` |
| 容器内端口 | `11030` |
| 项目目录 | `/vol1/1000/docker/compose/localhub` |
| 数据目录 | `/vol1/1000/docker/localhub/data` |
| PUID/PGID | `1000/1000` |
| 时区 | `Asia/Shanghai` |
| 管理员账号 | `admin` |
| 初始密码 | `admin` |

需要改端口、路径或 UID：

```bash
sudo LOCALHUB_PORT=11030 \
  LOCALHUB_APP_DIR=/vol1/1000/docker/localhub \
  PUID=1000 PGID=1000 \
  bash install.sh
```

已经存在 `.env` 时脚本默认拒绝覆盖。确认要重装：

```bash
sudo FORCE=1 bash install.sh
```

旧 `.env` 会先备份为 `.env.bak.<时间戳>`，不会删除数据目录。

## 手动安装

```bash
# 1. 载入镜像
sudo docker load -i images/localhub-__VERSION__-amd64.tar
sudo docker load -i images/wollomatic-socket-proxy-1.14.0-amd64.tar

# 2. 建目录
sudo mkdir -p /vol1/1000/docker/localhub/data
sudo mkdir -p /vol1/1000/docker/compose/localhub

# 3. 放配置
sudo cp docker-compose.yml /vol1/1000/docker/compose/localhub/
sudo cp .env.example /vol1/1000/docker/compose/localhub/.env
sudo chmod 600 /vol1/1000/docker/compose/localhub/.env

# 4. 编辑 .env：默认 admin/admin 可直接使用；如需自定义口令则填 12-72 字节，并替换 Docker GID
DOCKER_GID=$(stat -c '%g' /var/run/docker.sock)
sudo sed -i "s/^LOCALHUB_DOCKER_GID=.*/LOCALHUB_DOCKER_GID=${DOCKER_GID}/" \
  /vol1/1000/docker/compose/localhub/.env

# 5. 启动
cd /vol1/1000/docker/compose/localhub
sudo docker compose up -d
sudo docker compose ps
```

访问：

```text
http://<飞牛IP>:11020
```

默认登录账号 `admin`，密码 `admin`。首次登录后建议在“系统设置 → 账户”修改密码；修改后的口令仍需 12-72 字节。

## 验证

```bash
curl -sS http://127.0.0.1:11020/health
sudo docker exec --user 1000:1000 localhub /localhub --selftest
```

`/health` 应为 HTTP 200；`--selftest` 应返回 `verified: true`。

## 反向代理

LocalHub 本身只提供 HTTP。放在 Lucky / NPM 后面时：

```dotenv
LOCALHUB_TRUST_PROXY=1
LOCALHUB_COOKIE_SECURE=1
```

然后：

```bash
cd /vol1/1000/docker/compose/localhub
sudo docker compose up -d
```

- `COOKIE_SECURE=1` 只在通过 HTTPS 访问时设置；
- 上游地址填 `http://<飞牛IP>:11020`；
- 不建议把 11020 直接暴露到公网。

## 升级

数据在 `/vol1/1000/docker/localhub/data`，升级镜像不会动数据。升级前建议先在界面做一次本地备份。

```bash
# 载入新版本镜像
sudo docker load -i localhub-<新版本>-amd64.tar

# 修改 .env 的 LOCALHUB_IMAGE
sudo sed -i 's/^LOCALHUB_IMAGE=.*/LOCALHUB_IMAGE=localhub:<新版本>/' \
  /vol1/1000/docker/compose/localhub/.env

cd /vol1/1000/docker/compose/localhub
sudo docker compose up -d
```

不要执行 `docker compose pull localhub`，本地镜像没有对应 registry。

## 说明

- 镜像内没有 Shell，排障使用 `/localhub --healthcheck`、`--selftest` 和容器日志。
- 不要给 `localhub` 加 `user: root` 或 `cap_drop: ALL`；入口需要以 root 启动并降权到 `PUID/PGID`。
- `PUID=0` 被应用明确禁止。
- Docker 集成只通过 `docker-socket-proxy`，`localhub` 不直接挂载 Docker Socket。
- 默认口令只用于首次初始化；管理员已写入数据库后，修改或删除 .env 中的口令都不会覆盖已有账户。
