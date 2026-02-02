# InspoFlow Backend (Go)

本仓库包含：

- `db/schema.sql`：PostgreSQL 表结构（MVP 草案 + 字典注释）
- `cmd/api`：Go 后端 API 服务骨架（分层结构已搭好，接口可逐步补全）

## 本地启动（示例）

1) 确保 PostgreSQL 已在宿主机运行（非 Docker 也可以）：

要求：`DATABASE_URL` 指向可访问的 Postgres 实例。

2) 初始化数据库（用 psql 执行 schema）：

```bash
# 推荐：用脚本（会自动读取 .env）
bash scripts/init-db.sh --local

# 或者：直接用 psql
# psql "$DATABASE_URL" -f db/schema.sql
```

3) 启动 API：

```bash
cp .env.example .env
go run ./cmd/api
```

## AI 服务（脚本解析）

项目里“解析剧本/脚本”的能力依赖一个**外部 AI 服务**（本仓库不包含该服务实现）。

- 后端通过环境变量 `AI_SERVICE_URL` 访问该服务（默认值：`http://127.0.0.1:8000`，见 `internal/config/config.go`）。
- 该 AI 服务需要提供接口：
  - `POST /api/v1/process`
  - `POST /api/v1/process/upload?url=...`

常见踩坑点：如果你的 Go API 跑在 Docker 容器里，但 AI 服务跑在宿主机（非 Docker），那么容器里访问 `127.0.0.1:8000` 指向的是**容器自身**，会连不上；应该改成：

```bash
AI_SERVICE_URL=http://host.docker.internal:8000
```

并且确保 AI 服务监听在可被容器访问的地址（通常需要用 `0.0.0.0:8000` 监听，而不是只监听 `127.0.0.1:8000`）。

## 写入 models 表（模型列表配置）

`models` 表用于给前端提供“可选模型列表”（`GET /api/v1/config`），也会被生成任务记录引用。

项目内提供了一个轻量的写入脚本（按 `provider+code` upsert）：

```bash
# 先准备数据库连接（会自动读取 .env 里的 DATABASE_URL）
cp .env.example .env

# dry-run：只校验/打印，不写库
bash scripts/seed-models.sh --file db/seeds/models.example.json --dry-run

# 真正写入（默认使用 db/seeds/models.json）
bash scripts/seed-models.sh --file db/seeds/models.json
```

## Docker 启动（包含数据库）

第一次启动时（当数据库卷是空的），Postgres 会自动执行 `db/schema.sql` 初始化表。
如果你修改了 `db/schema.sql` 想重新执行，可运行：`bash scripts/init-db.sh --docker`。

1) 准备环境变量：

```bash
cp .env.example .env
```

2) 启动（同时启动 `db` + `api`）：

```bash
docker compose up -d --build
```

可选（仅本地开发）：启动时自动执行 `db/schema.sql`

```bash
AUTO_MIGRATE=1 go run ./cmd/api
# 或者（Docker Compose）
AUTO_MIGRATE=1 docker compose up -d --build
```

健康检查：

- 本地 `go run`：`GET http://localhost:8080/healthz`
- Docker Compose：`GET http://localhost:5001/healthz`

API 文档（Swagger / OpenAPI）：

- `GET http://localhost:8080/openapi.yaml`：OpenAPI 3.0 规范文件
- `GET http://localhost:8080/swagger`：Swagger UI（前端资源使用 CDN；离线环境可把 `openapi.yaml` 导入 Swagger Editor/Insomnia/Postman）

## REST API（MVP 已接入）

- `POST /api/v1/auth/sms-codes`：请求短信验证码（MVP 暂未接入真实短信通道，仅落库验证码 hash）
- `POST /api/v1/auth/tokens`：创建访问 token（支持 `grant_type=sms_code|password`）
- `GET /api/v1/users/me`：获取当前用户信息（需要 `Authorization: Bearer <token>`）
- `GET /api/v1/users/me/credit-ledger`：分页获取当前用户积分明细（`?kind=spend&limit=20&offset=0`；需要 `Authorization: Bearer <token>`）
- `PATCH /api/v1/users/me`：更新昵称/头像（`avatar_asset_id` 支持传 `assets.id` 或 `https` 图片 URL；URL 会自动写入 `assets` 并回填 `avatar_asset_id`）
- `PUT /api/v1/users/me/password`：设置/修改密码（落库 `password_hash`）
- `GET /api/v1/projects`：项目列表（需要登录；返回当前用户创建的项目 + 当前用户作为团队成员参与的项目；传统分页：`?limit=20&offset=0`；）
- `POST /api/v1/projects`：创建项目（可选传 `cover_url` 作为项目封面）
- `GET /api/v1/projects/{projectId}`：项目详情
- `PATCH /api/v1/projects/{projectId}`：更新项目（支持修改 `name` / `cover_url` / `aspect_ratio` / `style_code`）
- `DELETE /api/v1/projects/{projectId}`：删除项目（软删除）
- `GET /api/v1/projects/{projectId}/team-members`：项目团队成员列表
- `POST /api/v1/projects/{projectId}/team-members`：添加项目团队成员（需要项目 owner 权限）
- `DELETE /api/v1/projects/{projectId}/team-members/{memberUserId}`：删除项目团队成员（需要项目 owner 权限）

## 文件上传（外部服务）

`/common/upload` 上传接口 **不在本仓库的 API 服务里**，由另一个服务提供。

说明：
- Swagger/OpenAPI 文档里可以把这个接口作为“外部服务接口”列出来，但如果你在 Swagger UI 里点 “Try it out”，浏览器可能会因为跨域（CORS）拦截请求；用 `curl` 则不受影响。

调用方式（`multipart/form-data`，字段名为 `file`）：

```bash
curl --location 'http://101.33.220.56/common/upload' \
  --form 'file=@"/Users/pengyao/Downloads/【InspoFlow】需求文档.docx"'
```

## 文件作用清单

- `/.env.example`：本地开发环境变量模板（HTTP 地址、`DATABASE_URL`、JWT 配置、`AUTO_MIGRATE`）。
- `/.gitignore`：忽略本地敏感/缓存/构建产物（如 `.env`、`.cache/`）。
- `/docker-compose.yml`：API 容器编排（构建 `Dockerfile`，端口映射，环境变量；用于“Go 在 Docker、Postgres 在宿主机”的模式）。
- `/go.mod`：Go module 与依赖声明（pgx、jwt、bcrypt 等）。
- `/go.sum`：Go 依赖校验/锁定（`go mod tidy` 生成）。

- `/db/schema.sql`：PostgreSQL 建表脚本（含枚举、表、索引、全文检索列、以及 `COMMENT ON` 数据字典注释）。
- `/db/README.md`：数据库设计说明（设计要点、待确认点、查看字段注释的方法）。

- `/cmd/api/main.go`：API 服务进程入口（启动 server、监听端口、优雅退出）。

- `/internal/app/server.go`：应用装配层（读取配置、连接 DB、可选执行 schema、初始化 repo/service/router，创建 `http.Server`）。

- `/internal/config/config.go`：配置结构体 + 从环境变量读取配置。
- `/internal/config/dotenv.go`：极简 `.env` 加载器（开发用，避免额外依赖）。

- `/internal/db/postgres.go`：Postgres 连接池初始化（pgxpool）；`AUTO_MIGRATE` 时读取并执行 `db/schema.sql`。

- `/internal/auth/jwt.go`：JWT 签发与解析（`Issue`/`Parse`，Claim 带 `uid`）。

- `/internal/httpapi/router.go`：HTTP 路由注册（已实现的 REST 资源，基于 Go 1.22 `ServeMux` 路由写法）。
- `/internal/httpapi/middleware/auth.go`：鉴权中间件（解析 `Authorization: Bearer ...`，把 `user_id` 写入 context）。
- `/internal/httpapi/response/response.go`：统一 JSON 响应封装（`{code,message,data}`；成功 `code=0`，未认证 `code=1`，失败 `code=2`；除未认证返回 401 外，其它失败 HTTP status 统一返回 200），提供 `OK/Created/Err`。

- `/internal/httpapi/handlers/health.go`：健康检查 `GET /healthz`。
- `/internal/httpapi/handlers/not_implemented.go`：统一返回 `501 not implemented` 的 handler（当前未挂载路由）。
- `/internal/httpapi/handlers/auth.go`：认证相关 handler（创建短信验证码资源、创建 token 资源：sms_code/password 两种 grant）。
- `/internal/httpapi/handlers/users.go`：用户资源 handler（`/api/v1/users/me` 获取/更新资料、设置密码）。
- `/internal/httpapi/handlers/projects.go`：项目资源 handler（`/api/v1/projects` 列表/创建，`/api/v1/projects/{id}` 查询/更新/软删）。

- `/internal/service/services.go`：Service 聚合与依赖注入（组装 `svcs.Auth / svcs.Users / svcs.Projects`）。
- `/internal/service/auth.go`：认证业务逻辑（短信码、JWT、密码登录校验；定义 `UserRepo/SMSCodeRepo` 接口）。
- `/internal/service/users.go`：用户业务逻辑（获取资料、更新昵称/头像、设置密码并生成 bcrypt hash）。
- `/internal/service/projects.go`：项目业务逻辑（创建/查询/更新/软删，含基础校验如名称<=30）。

- `/internal/repo/postgres/postgres.go`：Postgres repo 组装器（把 `pgxpool` 注入各 repo，实现 `service.Repos`）。
- `/internal/repo/postgres/users.go`：`users` 表相关 SQL（按手机号 upsert、按 ID 查询、更新资料、设置密码 hash、按手机号取密码 hash）。
- `/internal/repo/postgres/sms_codes.go`：`auth_sms_codes` 表相关 SQL（创建验证码记录、校验并原子消费）。
- `/internal/repo/postgres/projects.go`：`projects` 表相关 SQL（列表、创建、按 ID+owner 查询、PATCH 更新、软删除）。

## 生产环境 Docker 部署（Go 在 Docker，Postgres 不在 Docker）

目标：Go API 用 Docker 启动，但连接“宿主机上安装/运行的 PostgreSQL”（同一台机器的本地 DB，不跑在容器里）。

### 前提条件（宿主机 Postgres）

容器访问宿主机 Postgres 的前提是：宿主机上的 PostgreSQL **允许 TCP 连接**，并且监听的地址容器能访问到。

最常见需要确认的两点：

1) `postgresql.conf`：
   - `listen_addresses` 至少要包含宿主机网卡地址（开发常用 `'*'`）
2) `pg_hba.conf`：
   - 允许来自 Docker 网段/宿主机网关的连接（按需加一条 `host ...` 规则）

如果你的 Postgres 只监听 `127.0.0.1` 并且只允许本机连接，那么容器通常连不上（除非 Linux 下用 host network 模式，见下）。

### 方式 A（推荐，跨平台）：使用 `host.docker.internal`

本项目的 `docker-compose.yml` 已为 Linux 补了 `extra_hosts: host.docker.internal:host-gateway`（macOS/Windows Docker Desktop 默认支持该 hostname）。

1) 准备环境变量（示例）：

```bash
export DATABASE_URL='postgres://inspoflow:inspoflow@host.docker.internal:5432/inspoflow?sslmode=disable'
export JWT_SECRET='change-me-in-prod'
```

2) 启动 API 容器：

```bash
docker compose up -d --build
```

### 方式 B（Linux 专用）：host network

如果你在 Linux 上，并且希望容器直接使用宿主机网络（这样可以用 `127.0.0.1` 访问宿主机 Postgres）：

```bash
docker run -d --name inspoflow-api \
  --network host \
  -e HTTP_ADDR=':8080' \
  -e DATABASE_URL='postgres://inspoflow:inspoflow@127.0.0.1:5432/inspoflow?sslmode=disable' \
  -e JWT_SECRET='change-me-in-prod' \
  inspoflow:latest
```

注意：`--network host` 在 macOS/Windows Docker Desktop 上不可用/行为不同，所以只推荐 Linux。

### 关于 `AUTO_MIGRATE`

生产环境建议保持 `AUTO_MIGRATE=0`，用独立的迁移流程管理数据库变更。
开发环境可以用 `AUTO_MIGRATE=1` 让服务启动时执行 `db/schema.sql`（见上文）。

### 数据库迁移（migrations）

项目提供了一个轻量的 SQL 迁移脚本，适合在生产环境按版本逐个应用变更（而不是每次都跑整份 `db/schema.sql`）。

- 迁移文件目录：`db/migrations/*.sql`（按文件名的字典序执行）
- 执行脚本：`scripts/migrate-db.sh`
- 迁移记录表：`schema_migrations(version text primary key, applied_at timestamptz)`

示例：

```bash
# 本地 psql + DATABASE_URL
bash scripts/migrate-db.sh --local

# 使用 docker compose 里的 db 容器执行
bash scripts/migrate-db.sh --docker
```

最近新增（2026-01-31）：
- `db/migrations/20260131_01_models_max_concurrency.sql`：为网关 worker 添加 `models.max_concurrency`（按模型配置并发）
- `db/migrations/20260131_02_jobs_queued_indexes.sql`：为 `*_jobs` 的 `status=queued` 轮询加索引（提高网关抢占/轮询性能）
- `db/migrations/20260131_03_model_type_images_videos.sql`：把 `model_type` 枚举值从 `image/video` 迁移为 `images/videos`

说明：
- 网关/任务执行器已拆分到独立目录（例如 `InspoFlow-Job`）；本仓库主要负责 API + 数据库 schema/migrations。
