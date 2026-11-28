# P6.2 浏览器截图与布局检查

截图来自真实 P6.2 前端构建（`/tmp/p62-ui-localhub`）与真实测试 WebDAV（`127.0.0.1:18095`），浏览器视口如下。

## 桌面端

| 文件 | 视口 | 主题 | 内容 |
|---|---|---|---|
| `../browser/desktop-light-webdav.png` | 1280×960 | LIGHT | WebDAV 面板、启用、服务器/用户/密码脱敏、远程目录、连接正常、测试/保存 |
| `../browser/desktop-light-remote-success.png` | 1280×960 | LIGHT | 历史顶部：远程“上传成功”badge 与远程路径；WebDAV 面板仍连接正常 |
| `../browser/desktop-light-remote-failed.png` | 1280×960 | LIGHT | 本地成功但远程失败、错误原因与“重试上传” |
| `../browser/desktop-dark-webdav.png` | 1280×960 | DARK | 深色 WebDAV 面板与远程成功历史 |
| `../browser/desktop-auto-webdav.png` | 1280×960 | AUTO（本机解析为 LIGHT） | AUTO 主题下的 WebDAV 面板 |

## 移动端

| 文件 | 视口 | 主题 | 内容 |
|---|---|---|---|
| `../browser/mobile-auto-webdav.png` | 390×844 | AUTO（本机解析为 LIGHT） | 底部抽屉、单列 WebDAV 表单 |
| `../browser/mobile-light-webdav.png` | 390×844 | LIGHT | 浅色单列 WebDAV 表单 |
| `../browser/mobile-dark-webdav.png` | 390×844 | DARK | 深色单列 WebDAV 表单 |
| `../browser/mobile-dark-history.png` | 390×844 | DARK | 移动端历史：远程“上传成功”badge、远程路径 |

## 检查结论

- 桌面端 WebDAV 面板为双列布局；历史与计划并排，WebDAV 区域跨列在底部。
- 移动端为单列抽屉；字段未溢出，按钮可点击。
- 三种主题均保持文本对比度与远程 badge 可辨识。
- 密码字段显示占位“已设置，留空不修改”，不显示明文。
- 远程失败行显示“本地备份成功，异地备份失败”，不改变本地“成功”badge。
- 移动端外观按钮在面板打开时被遮罩；截图前先关闭面板切换主题，再重新打开，未修改产品行为。
