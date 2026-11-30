LocalHub 离线部署包与 amd64 Docker 镜像。

## 镜像

```bash
docker pull ghcr.io/laoxugarage/localhub:__VERSION__
```

## 发布文件

- `LocalHub-offline-__VERSION__-amd64-deploy.tar.gz`：Compose、安装脚本、配置样例和说明，不包含镜像
- `localhub-__VERSION__-amd64.tar`：LocalHub 镜像，供离线部署
- `SHA256SUMS`：以上文件的校验和

## 离线安装

```bash
sha256sum -c SHA256SUMS
tar -xzf LocalHub-offline-__VERSION__-amd64-deploy.tar.gz
cd LocalHub-offline-__VERSION__-amd64
mkdir -p images
mv ../localhub-__VERSION__-amd64.tar images/
sudo bash install.sh
```

默认端口 `11020`，数据目录 `/vol1/1000/docker/localhub/data`。

单容器部署：Compose 只启动 `localhub` 一个容器，直接只读挂载 `/var/run/docker.sock`，不再启动 Socket Proxy。

默认管理员账号和初始密码均为 `admin`，首次登录后建议修改密码（新口令需 12–72 字节）。

登录会话默认保持 90 天，关闭浏览器后再次打开无需重新登录；可通过 `LOCALHUB_SESSION_TTL` 调整，范围为 5 分钟至 365 天。
