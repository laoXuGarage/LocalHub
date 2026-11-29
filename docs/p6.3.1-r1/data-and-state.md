# P6.3.1-R1 数据结构与状态：恢复预览

## 1. 预览响应新增字段

`POST /api/admin/backup/runs/{id}/restore-preview` 的响应在 P6.3.1 基础上新增：

```json
{
  "requested": ["bookmarks", "layouts"],
  "selected": ["database", "bookmarks", "layouts"]
}
```

| 字段 | 类型 | 语义 |
| --- | --- | --- |
| `requested` | `string[]` | 用户通过 scope 主动选择的业务内容，不含自动补齐项；内容为空时为 `[]` |
| `selected` | `string[]` | 后端实际纳入恢复确认的内容，包含自动补齐的 `database`；内容为空时为 `[]` |

二者都不是执行恢复的指令，只记录预览阶段的选择结果。P6.3.1-R1 仍没有执行恢复接口。

## 2. 内容项结构

`content[]` 每项保持 P6.3.1 字段：

| 字段 | 类型 | R1 语义 |
| --- | --- | --- |
| `key` | `database \| bookmarks \| layouts \| icons \| config` | 内容标识 |
| `available` | `bool` | 真实数量大于 0（数据库为完整性通过）才为 `true` |
| `count` | `number` | 真实数量；不可用时为 `0` |
| `detail` | `string` | 数量说明 |
| `requires` | `string[]?` | 依赖内容；书签、布局、配置为 `["database"]`，图标无此字段 |
| `independent` | `bool` | 是否可独立恢复；图标为 `true`，书签、布局、配置为 `false` |

## 3. 可用性判定

| 内容 | 判定 |
| --- | --- |
| `database` | SQLite 完整性检查通过，`available=true`、`count=1` |
| `bookmarks` | `bookmark_count > 0` |
| `layouts` | `layouts.desktop + layouts.mobile > 0` |
| `icons` | `icon_count > 0` |
| `config` | 必要业务配置数量 > 0（当前为网络探测目标等配置） |

任一项数量为 0时，该项必须 `available=false`、`count=0`，不得以“字段存在”代替真实数量。

## 4. scope 到内容的映射

| scope | 主动选择 `requested` | 实际纳入 `selected` |
| --- | --- | --- |
| `all` | 所有实际可用内容（数据库、书签、布局、图标、配置中可用的项） | `requested` + 必要时已有的 `database`；顺序固定 |
| `bookmarks_layouts` | 实际存在的书签、布局；两者都可为空 | 有书签或布局时：`database` + 实际存在的书签/布局 |
| `icons` | 实际存在的图标 | 仅 `icons`；不加数据库 |
| `config` | 实际存在的配置 | `database` + `config` |

固定输出顺序：`database, bookmarks, layouts, icons, config`。某 scope 无任何可用内容时，`requested=[]`、`selected=[]`。

## 5. 状态与兼容性

R1 不新增状态枚举，沿用 P6.3.1：

- 预览状态：`idle | inspecting | ready | incompatible | corrupted | failed`
- 兼容性：`compatible | upgradeable | incompatible | corrupted`

内容可用性与 scope 依赖只影响 `ready` 状态下的 `content`、`requested`、`selected`；不改变校验失败、损坏、不兼容和并发状态的处理。

## 6. 数据不变

预览只读取备份归档，解包到临时目录后做 SHA-256、TAR/GZIP、路径、SQLite、必需文件和兼容性检查。预览不写当前数据库、图标目录、配置或备份目录；不创建快照，不回滚。R1 的 `data-before-preview.txt` 与 `data-after-preview.txt` 校验和一致。
