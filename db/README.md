# InspoFlow 数据库表结构（PostgreSQL 草案）

对应需求文档核心链路：手机号登录 → 项目创建/上传剧本 → 解析任务 → 设定管理（角色/场景/物品）→ 分镜制作（图片/视频生成与采用）→ 全片预览 → 素材包导出。

## 文件

- `db/schema.sql`：可直接在 PostgreSQL 执行的建表 SQL（偏 MVP，保留扩展空间）。

## 设计要点（便于和产品/研发对齐）

- **多租户隔离**：核心资源（`projects`、`settings`、`episodes`、`shots`）均通过 `owner_user_id` 或 `project_id` 归属用户；查询时建议强制带上归属条件。
- **统一素材表**：`assets` 用来承载“上传文件 / 生成图片 / 生成视频 / 导出包”等所有二进制对象的元数据（实际文件建议存对象存储，表里存 `storage_key/url` 等）。
- **积分充值套餐**：`credit_packages` 维护“积分数量 ↔ 售价（元）”的固定映射（用于客户端展示与下单参数校验），通过 `is_active/sort_index` 控制上下架与排序。
- **积分明细/对账**：`credit_ledger` 作为积分账本，记录每一笔积分变动（入账/扣费/调整）；`users.credits_balance` 作为余额快照用于快速读取。扣费类型用 `spend_type_code`（text）承载，可由 config 灵活映射展示/定价。
- **生成任务与产物分离**：
  - 任务：`*_jobs`（记录 prompt / model / params / 状态 / 错误）
  - 产物：`setting_images`、`shot_images`、`shot_videos`（一条产物对应一个 `asset_id`）
- **“采用”逻辑**：
  - 设定图：`setting_images.is_selected`
  - 分镜视频：`shots.adopted_video_id` 指向 `shot_videos`
- **分镜排序**：`shots.sort_index` 支持拖拽改顺序；插入镜头时可通过“整体 shift”或“重新编号”实现。
- **搜索**：`settings.search_tsv`、`shots.search_tsv` 用 GIN 做全文检索（满足“搜索分镜/关键词/角色/场景/物品”的一部分需求；角色/场景/物品还需 join `settings`）。

## 需要产品确认的点（可能影响表结构）

1. **“剧集”是否必需**：如果实际只有一个剧集，可去掉 `episodes`，让 `shots` 直接挂到 `projects`。
2. **视频生成的“第三种模式”**：需求写“三个生成视频模式”但文档只详细了两个；`video_mode` 里预留了 `other`。
3. **账号体系**：目前只按手机号登录；如果后续加微信/邮箱/团队协作，需要扩展 `users` 与 `auth` 相关表。
4. **设定字段**：文档里提到“类型为角色时字段更多”，但具体字段未给全；当前用 `description/generation_prompt/params(jsonb)` 承接，可后续拆字段。

## 运行方式（示例）

在目标数据库执行：

```sql
\i db/schema.sql
```

## 字段含义查看方式

`db/schema.sql` 已为 **每个表/字段** 添加了 PostgreSQL 原生注释（`COMMENT ON ...`），推荐用以下方式查看：

- psql 查看表结构 + 注释：`\d+ <table_name>`
- SQL 查询字段注释：

```sql
SELECT
  c.table_name,
  c.column_name,
  col_description((c.table_schema || '.' || c.table_name)::regclass, c.ordinal_position) AS comment
FROM information_schema.columns c
WHERE c.table_schema = 'public'
  AND c.table_name = 'settings'
ORDER BY c.ordinal_position;
```
