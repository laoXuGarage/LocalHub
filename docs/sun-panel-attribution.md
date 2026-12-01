# sun-panel 视觉皮肤来源说明

本仓库 v2.000 起的首页视觉语言移植自开源项目 **sun-panel v1.3.0**：

- 项目地址：https://github.com/hslr-s/sun-panel
- 许可证：MIT License，Copyright (c) 2023 红烧猎人
- 许可证副本：`web/vendor/sun-panel/LICENSE`

## 使用了什么

| 内容 | 说明 |
|---|---|
| 壁纸资源 | `web/public/sunpanel-wallpaper.webp`，取自 sun-panel v1.3.0 `src/assets/defaultBackground.webp` |
| 页头结构 | 「品牌名 \| 时钟」居中页头 + 下方胶囊搜索框 |
| 图标宫格 | 70×70 半透明深色圆角方块承载图标、下方带投影的白色标签、悬停外发光 |
| 分组布局 | 以分组标题 + 均匀宫格纵向排列，替代原先参差的 2×2 文件夹平铺 |
| 右下角按钮 | 竖排半透明常驻操作按钮 |

## 没有使用什么

- 未使用、未逆向 sun-panel v2.0 及之后的任何闭源版本代码、接口或数据；
- 未复制 sun-panel 的后端（Gin）代码与 API 契约；
- LocalHub 的业务逻辑、鉴权、书签接口、布局存储、备份与 Docker 集成仍为自有实现。

## 保留义务

MIT 许可证要求在软件的所有副本或实质性部分中保留上述版权声明与许可声明。
本仓库通过 `web/vendor/sun-panel/LICENSE` 与 `web/src/sunpanel.css` 文件头的署名满足该要求。
