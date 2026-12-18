# PawPrint 爪迹

PawPrint 是一个面向宠物店的经营管理 SaaS 重建项目。当前仓库以 `files/` 中的产品文档、数据模型、API 规范和测试用例为事实来源，按“后端基础设施 + 安全核心 + 业务模块 + 管理后台”的方式逐步实现。

## 当前代码概览

项目采用前后端分离结构：

```text
.
├── admin/                  # React 19 + TypeScript 管理后台
├── backend/                # Go + Gin + GORM 后端服务
├── docs/superpowers/       # 重建设计与阶段实施计划
└── files/                  # 产品规格、OpenAPI、数据库 schema、seed、设计稿
```

后端当前实现了基础服务入口、配置加载、统一响应、错误码、分页、金额和时间工具包，以及认证、RBAC、多门店隔离、限流、幂等、CORS、日志、恢复和 trace id 等中间件。

业务模块位于 `backend/internal/module/`，每个模块基本遵循：

```text
model.go -> repo.go -> service.go -> handler.go -> router.go
```

已存在模块包括：

- `auth`: 登录、刷新 token、切换门店、登出
- `dashboard`: 门店经营概览
- `appointment`: 预约列表、创建、详情、状态流转、取消、可用时段
- `boarding`: 寄养入住、退房、照护记录
- `pet`: 宠物档案、健康记录、体重记录
- `member`: 会员列表、会员详情、储值充值和调整
- `inventory`: 销售出库、采购入库、库存调整、库存预警
- `settlement`: 结算单创建、支付、退款、作废
- `notification`: 通知发送入口
- `analytics`: 数据分析报表
- `setting`: 系统设置读取和更新

管理后台位于 `admin/`，使用 React 19、TypeScript、Vite、React Router（`react-router`）、Zustand、Axios 和 Tailwind CSS v4，图标用 lucide-react。当前页面覆盖登录、仪表盘、预约、寄养、宠物、会员、库存、结算、门店与员工管理、数据分析和设置（含微信、短信等商户集成配置），另有独立登录的平台后台（`/platform`，商户开通与管理）。技术栈和目录细节见 `admin/README.md`。

## 技术栈

后端：

- Go module: `pawprint/backend`
- Gin
- GORM
- PostgreSQL 15+
- Redis 7+
- JWT: access token + refresh token
- Docker / Docker Compose

前端：

- React 19
- TypeScript
- Vite
- React Router（`react-router`）
- Zustand
- Axios
- Tailwind CSS v4
- lucide-react

## 本地运行

### 1. 启动数据库和 Redis

```bash
cd backend
docker compose up -d
```

`backend/docker-compose.yml` 会启动：

- PostgreSQL: `localhost:5432`
- Redis: `localhost:6379`

### 2. 准备后端环境变量

```bash
cd backend
cp .env.example .env
```

默认 `.env.example`：

```env
APP_ENV=dev
HTTP_PORT=8080
DB_DSN=postgres://pawprint:pawprint@localhost:5432/pawprint?sslmode=disable
REDIS_ADDR=localhost:6379
JWT_ACCESS_SECRET=change-me-access-secret
JWT_REFRESH_SECRET=change-me-refresh-secret
JWT_ACCESS_TTL=2h
JWT_REFRESH_TTL=720h
DEFAULT_TIMEZONE=Asia/Shanghai
# 定时任务：到店提醒和疫苗到期扫描（每 10 分钟）、微信通知发送（每 30 秒）、公众号粉丝同步（每 12 小时）；多台服务器都开着也只有一台在跑
SCHEDULER_ENABLED=true
# 开启后，商户在后台配好公众号或小程序的消息模板即可收到微信通知
FEATURE_WECHAT_ENABLED=false
# 登录时没填商户编码就用这个商户；不设置时为迁移 000004 建的 default，设为 none 则必须填写
DEFAULT_TENANT_CODE=default
# 加密各商户微信、短信密钥的主密钥：32 字节，base64 或 hex，例如 openssl rand -base64 32 生成
TENANT_SECRET_KEY=
```

微信和短信的 AppID、密钥按商户配置，加密保存在数据库，接口为 `GET /api/v1/integrations` 和 `PUT /api/v1/integrations/{wechat_mini|wechat_mp|sms}`（需要 `setting:manage` 权限，密钥只能写入、不能读出）。旧的 `WECHAT_MINI_APPID`、`WECHAT_MINI_SECRET`、`WECHAT_MP_APPID`、`WECHAT_MP_SECRET`、`SMS_PROVIDER`、`SMS_ACCESS_KEY`、`SMS_SECRET`、`SMS_SIGN` 环境变量如果设置了，服务启动时会一次性导入默认商户（需要先设置 `TENANT_SECRET_KEY`）；之后以后台配置为准。

`APP_ENV=prod` 时，小程序的每个请求都必须带请求头 `X-Wx-AppId`（小程序端取 `wx.getAccountInfoSync().miniProgram.appId`；`miniprogram/utils/api.js` 已封装好，见 `miniprogram/README.md`），后端按它确定商户，并用该商户的 AppSecret 向微信换取 openid。非生产环境下可以不带，此时按门店确定商户；商户没配置小程序时，登录的 code 直接当作 openid，仅供开发调试。

生产或共享环境中必须替换 `JWT_ACCESS_SECRET` 和 `JWT_REFRESH_SECRET`。

### 3. 初始化数据库

当前仓库提供 SQL 迁移文件，但没有封装迁移 CLI。可以直接用 `psql` 执行：

```bash
export DB_DSN='postgres://pawprint:pawprint@localhost:5432/pawprint?sslmode=disable'
psql "$DB_DSN" -f backend/migrations/000001_init_schema.up.sql
psql "$DB_DSN" -f backend/migrations/000002_seed_data.up.sql
psql "$DB_DSN" -f backend/migrations/000003_auth_lockout_idempotency.up.sql
psql "$DB_DSN" -f backend/migrations/000004_multi_tenant.up.sql
psql "$DB_DSN" -f backend/migrations/000005_tenant_id_required.up.sql
psql "$DB_DSN" -f backend/migrations/000006_row_level_security.up.sql
psql "$DB_DSN" -f backend/migrations/000007_unique_mini_program_appid.up.sql
psql "$DB_DSN" -f backend/migrations/000008_notification_read_at.up.sql
psql "$DB_DSN" -f backend/migrations/000009_wechat_notifications.up.sql
```

迁移 000006 为业务表开启了数据库行级安全（RLS）：每个连接只能看到、写入自己商户的数据。**超级用户和带 BYPASSRLS 的角色不受 RLS 约束**，而 Docker 官方镜像里 `POSTGRES_USER` 建的账号正是超级用户。所以迁移用上面的账号执行，服务改用一个普通角色连接：

```bash
psql "$DB_DSN" -v app_password="'换成强密码'" -f backend/deploy/app_role.sql
# 然后把服务的 DB_DSN 改成 pawprint_app 账号，例如
# DB_DSN=postgres://pawprint_app:换成强密码@localhost:5432/pawprint?sslmode=disable
```

以后新的迁移加了表，再执行一次 `app_role.sql` 补授权（可重复执行）。服务启动时如果发现连接的是超级用户或带 BYPASSRLS 的角色，会打印警告：这时商户隔离只靠应用层过滤。

平台后台（`/platform`，用于开通、停用商户和重置商户账号密码）使用单独的账号，用下面的命令创建或重置（密码至少 12 位，从 `PLATFORM_ADMIN_PASSWORD` 或标准输入读取）：

```bash
cd backend && DB_DSN="$DB_DSN" go run ./cmd/platform-admin -username ops
```

开通商户时会建好首个门店、商户管理员账号，以及默认的会员等级、服务分类、房型和门店设置。员工登录时填写商户编码；单商户部署可以留空，使用 `DEFAULT_TENANT_CODE` 指定的默认商户。

种子数据中的演示账号密码统一为：

```text
用户名: admin
密码: pawprint123
```

其他演示用户也使用相同密码，例如 `frontdesk`、`finance`。

### 4. 启动后端

```bash
cd backend
set -a
source .env
set +a
make dev
```

服务默认监听：

```text
http://localhost:8080
```

健康检查：

```bash
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

### 5. 启动管理后台

```bash
cd admin
npm install
npm run dev
```

前端默认监听：

```text
http://localhost:5173
```

Vite 开发环境会把 `/api` 代理到 `http://localhost:8080`。

## API 约定

API base path:

```text
/api/v1
```

认证：

```text
Authorization: Bearer <access_token>
X-Store-Id: <store_id>
```

统一响应结构：

```json
{
  "code": 0,
  "message": "ok",
  "data": {}
}
```

核心路由：

```text
POST /api/v1/auth/login
POST /api/v1/auth/refresh
POST /api/v1/auth/switch-store
POST /api/v1/auth/logout

GET  /api/v1/dashboard/summary
GET  /api/v1/appointments
POST /api/v1/appointments
GET  /api/v1/appointments/:id
POST /api/v1/appointments/:id/transitions
POST /api/v1/appointments/:id/cancel
GET  /api/v1/appointments/available-slots

GET  /api/v1/boarding-orders
POST /api/v1/boarding-orders/check-in
GET  /api/v1/boarding-orders/:id
POST /api/v1/boarding-orders/:id/check-out
GET  /api/v1/boarding-orders/:id/care-logs
POST /api/v1/boarding-orders/:id/care-logs

POST /api/v1/pets
GET  /api/v1/pets/:id
POST /api/v1/pets/:id/health
POST /api/v1/pets/:id/weights
GET  /api/v1/customers/:id/pets

GET  /api/v1/customers
GET  /api/v1/customers/:id
POST /api/v1/customers/:id/wallet
PUT  /api/v1/customers/:id/wallet

POST /api/v1/inventory/sale-out
POST /api/v1/inventory/purchase-in
POST /api/v1/inventory/adjust
GET  /api/v1/inventory/alerts

GET  /api/v1/settlements
POST /api/v1/settlements
POST /api/v1/settlements/:id/pay
POST /api/v1/settlements/:id/refund
POST /api/v1/settlements/:id/void

POST /api/v1/notifications/send
GET  /api/v1/analytics/report
GET  /api/v1/settings
GET  /api/v1/settings/:key
PUT  /api/v1/settings/:key
```

## 测试和构建

后端：

```bash
cd backend
make test
make lint
make build
```

前端：

```bash
cd admin
npm run build
```

当前常用验证门禁：

```bash
cd backend && go test ./...
cd admin && npm run build
```

后端集成测试连真实数据库，默认跳过。要运行时，`PAWPRINT_TEST_DSN` 必须是上面 `app_role.sql` 建的普通角色（不能是超级用户），否则 RLS 测试会失败；测试夹具自己会另开一个绕过 RLS 的连接：

```bash
PAWPRINT_TEST_DSN='host=localhost dbname=pawprint_test user=pawprint_app password=... sslmode=disable' go test ./internal/router/
```

## 数据和业务约束

核心业务约束来自 `files/PawPrint宠物店SaaS开发文档.md`、`files/schema.sql` 和 `files/测试用例.md`：

- 金额统一以“分”为单位存储和计算
- 时间统一存储为 UTC，展示层按门店时区转换
- 多商户隔离：应用层每个查询都带商户条件，数据库层用行级安全兜底；门店隔离由 `X-Store-Id` 和 store-scope 中间件约束
- 主要业务表使用 `deleted_at` 软删除
- 预约、寄养、结算等模块通过状态机控制合法流转
- 写操作设计上支持幂等键 `Idempotency-Key`

## 资料入口

- 产品开发文档: `files/PawPrint宠物店SaaS开发文档.md`
- OpenAPI: `files/openapi.yaml`
- 数据库 schema: `files/schema.sql`
- 演示数据: `files/seed.sql`
- 测试用例: `files/测试用例.md`
- 重建设计: `docs/superpowers/specs/2026-06-02-pawprint-rebuild-design.md`
- 阶段计划: `docs/superpowers/plans/2026-06-02-pawprint-phase1-2.md`

## 开发注意事项

- 后端业务接口默认需要 JWT 和 `X-Store-Id`。
- `super_admin` 可在 store-scope 中使用 `X-Store-Id: *` 做跨门店查询，但具体 repo 层仍需按业务明确处理。
- 新增后端模块时，优先保持 `handler -> service -> repo` 的依赖方向。
- 新增业务行为时优先补测试，尤其是状态机、金额、库存、储值和门店隔离逻辑。
- `backend/docker-compose.yml` 当前只编排 PostgreSQL 和 Redis，不是完整应用部署编排。
