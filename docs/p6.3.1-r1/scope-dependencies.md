# P6.3.1-R1 scope 依赖说明

## 1. 依赖原因

SQLite 数据库是书签、布局和必要业务配置的存储载体。只恢复书签、布局或配置而不恢复数据库，无法保证内容一致，因此这些 scope 必须自动包含数据库。

图标是归档中的独立文件，不依赖 SQLite 数据库，恢复图标不需要同时恢复数据库。

## 2. 依赖矩阵

| scope | 业务内容 | 自动带 `database` | 可选前提 |
| --- | --- | --- | --- |
| `all` | 所有实际可用内容 | 是（数据库正常时） | 至少一项内容可用 |
| `bookmarks_layouts` | 书签、布局 | 是 | 书签或布局至少一项真实存在 |
| `icons` | 图标文件 | 否 | 图标至少一个 |
| `config` | 必要业务配置 | 是 | 配置至少一项 |

## 3. 选择语义

| 情况 | `requested` | `selected` | 前端说明 |
| --- | --- | --- | --- |
| 全部可用 | 数据库、书签、布局、图标、配置 | 与 `requested` 相同 | 主动选择与实际纳入一致 |
| 书签与布局 | 书签、布局 | 数据库、书签、布局 | 显示自动包含数据库依赖 |
| 必要配置 | 配置 | 数据库、配置 | 显示自动包含数据库依赖 |
| 图标 | 图标 | 图标 | 不显示数据库依赖 |
| 空范围 | `[]` | `[]` | 该 scope 禁用，不提供虚假选择 |

## 4. 空内容处理

- 书签数为 0：`bookmarks.available=false`、`count=0`；`bookmarks_layouts` 若布局也为 0，则整个 scope 禁用。
- 布局总数为 0：`layouts.available=false`、`count=0`；若书签也为 0，则 `bookmarks_layouts` 禁用。
- 图标数为 0：`icons.available=false`、`count=0`；`icons` 禁用，显示“备份不含图标”。
- 配置数为 0：`config.available=false`、`count=0`；`config` 禁用，显示“无必要配置”。
- 所有业务内容为 0：仅数据库可用；`all` 的 `requested`/`selected` 只含 `database`，其余 scope 均为空。

## 5. 前端行为

`restoreScopeAvailable(scope, content)` 只依据真实 `available`：

- `bookmarks_layouts`：书签或布局任一可用。
- `icons`：图标可用。
- `config`：配置可用。
- `all`：任一内容可用；正常备份中数据库可用，因此 `all` 通常可选。

禁用范围在界面上直接显示原因，不提供“独立恢复”或绕过数据库的选项。选择摘要分为“主动选择”和“实际纳入”两行；当 `selected` 含 `database` 而 `requested` 不含时，显示依赖说明。

## 6. 对照证据

- 旧行为：[`docs/p6.3.1/api/preview-ready-all.json`](../p6.3.1/api/preview-ready-all.json) 中布局 `available=true, count=0`，`selected` 含布局；`bookmarks_layouts` 旧样本不带数据库。
- 新行为：[`api/preview-ready-bookmarks_layouts.json`](api/preview-ready-bookmarks_layouts.json)、[`api/preview-ready-config.json`](api/preview-ready-config.json)、[`api/preview-ready-icons.json`](api/preview-ready-icons.json)。
- 截图：[`desktop-light-dependency.png`](screenshots/desktop-light-dependency.png)、[`mobile-light-dependency.png`](screenshots/mobile-light-dependency.png)。
