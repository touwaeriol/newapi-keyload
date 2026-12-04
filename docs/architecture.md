# 架构说明（KeyDispatch · 上 key 渠道分发平台）

供应商把渠道（上游 Key）维护到本平台，平台按管理员配置的规则自动推送到远程站点（new-api 类型），并定时回拉远程状态和已用额度。业务规则以设计说明为准：`.project-files/designs/keyload-ui/design-notes.md`（第 3–8 节）。

## 1. 技术栈

| 层 | 选型 |
|---|---|
| 后端 | Go 1.25 + Gin + GORM v2 |
| 数据库 | PostgreSQL（唯一支持的数据库，16 测试） |
| 缓存 | Redis（go-redis v9；远程站点登录 session、锁等） |
| 权限 | Casbin（账号权限任务接入） |
| 定时任务 | gocron（定时同步任务接入） |
| 前端 | `web/`：new-api 同款前端（React 19 + Rsbuild + Base UI + Tailwind + TanStack），生产构建 embed 进二进制 |
| 测试 | testify；真实 PostgreSQL 用 `fergusstrange/embedded-postgres`，Redis 用 `miniredis` |

## 2. 目录结构

```
main.go            入口：读环境变量 → 连库并迁移 → 连 Redis → 注册路由 → 启动 HTTP；embed web/dist
common/            通用工具：env 配置（Config / LoadConfig）、JSON 包装、日志、统一响应、凭据加解密与掩码、Redis、embed FS
constant/          枚举：角色、启停状态、站点类型 / 认证方式、推送状态、推送操作 / 触发方式、同步触发方式、删除状态
model/             GORM 模型与数据访问；main.go 负责连库和 AutoMigrate（新模型加到 AllModels）
dto/               请求 / 响应结构
service/           业务逻辑（账号权限、站点适配层、规则解析、模板合并、推送引擎、同步、概括）
controller/        HTTP handler：解析参数 → 调 service → common.ApiSuccess / ApiError
router/            路由：api-router.go（/api/*）、web-router.go（SPA 托管）
middleware/        中间件：Recover、RequestId、UserAuth（登录）、Authorize（Casbin 路由权限）及取当前用户的辅助方法
testutil/          测试设施：StartPostgres（embedded PG）、StartRedis（miniredis）
web/               前端（new-api web/ + 原型 v3 补丁，接真实 /api/*）
docs/              文档（只允许 .md 入库）
```

分层：`router → controller → service → model`，controller 不直接写复杂业务，model 不依赖 service。

### 约定
- JSON 一律用 `common.Marshal / Unmarshal / UnmarshalJsonStr / DecodeJson`，业务代码不直接调 `encoding/json`。
- 接口响应统一 `{"success": bool, "message": string, "data": any}`，业务错误也返回 HTTP 200 + `success=false`（与 new-api 前端一致）；未知 `/api/*` 返回 404 JSON。
- 配置全部来自环境变量（见 `.env.example`）：`SQL_DSN`、`REDIS_CONN_STRING`、`SESSION_SECRET`、`SESSION_COOKIE_SECURE`、`INITIAL_ADMIN_USERNAME` / `INITIAL_ADMIN_PASSWORD`、`CRYPTO_SECRET`、`PORT`、`GIN_MODE`、`DEBUG`、`SYNC_ENABLED`、`SQL_MAX_IDLE_CONNS` / `SQL_MAX_OPEN_CONNS` / `SQL_MAX_LIFETIME`。`SESSION_SECRET`、`CRYPTO_SECRET`、`SQL_DSN` 必填。
- 布尔默认值不要用 GORM `default:true`，在 service 里设；会被显式设成 0 的整数字段（如 `sync_interval`）也不要加 `default` 标签。
- 任何真实密钥不进代码、文档、提交、日志；写推送日志前用 `common.MaskSecret` 脱敏。

## 3. 数据模型（`model/`）

| 表 | 模型 | 说明 |
|---|---|---|
| user_sessions | `UserSession` | 登录会话：sid、user_id、refresh 密钥的 HMAC、签发时的 auth_version、ip / user_agent、过期和撤销时间 |
| users | `User` | new-api 用户字段子集：username（唯一）、password（bcrypt）、display_name、role（1 供应商 / 10 管理员 / 100 超管，数值同 new-api）、status（1 启用 / 2 禁用）、email、auth_version、软删除。不含 2FA、Passkey、OAuth、访问令牌相关字段 |
| options | `Option` | 系统设置 KV（key 主键） |
| sites | `Site` | 推送目标：name、type（`new-api` / `mangoglow`）、base_url、auth_type（`api_key` / `password`）、credential（**AES-256-GCM 加密**，JSON 不输出）、credential_user_id（api_key 方式下发 `New-Api-User`）、login_username（password 方式）、user_id（创建者）、status（1 启用 / 2 停用）、sync_interval（分钟，0 关闭，默认 10 由 service 设）、last_synced_at、last_sync_status、remark |
| site_channel_types | `SiteChannelType` | 站点可接收的渠道类型：(site_id, channel_type) 唯一，base_url_rule（空 = `base_url == null`） |
| templates | `Template` | (site_id, channel_type) 唯一；attributes 为 JSON 文本，键同 new-api 渠道字段（group、models、model_mapping、priority、weight、tag、auto_ban、status_code_mapping、param_override、test_model、name_rule …） |
| channels | `Channel` | 字段对齐 new-api `model.Channel` 主要字段（type、key、models、group、base_url、model_mapping、priority、weight、tag、auto_ban、status_code_mapping、param_override、header_override、setting、settings、channel_info 多 Key 信息 …）+ owner_id、delete_state（0 正常 / 1 删除中 / 2 删除部分失败）、delete_reason。可空指针字段 = 供应商未填，模板可补 |
| push_records | `PushRecord` | (channel_id, site_id) 唯一：status（pending / pushing / pushed / failed / skipped）、reason、remote_channel_id、template_id、标记 disabled_by_site / remote_archived / pending_sync / withdrawn、merged_fields（合并后字段快照，含来源 supplier / template）、used_quota、last_pushed_at、last_synced_at |
| push_logs | `PushLog` | 每次远程调用一条：channel_id、channel_name、site_id、owner_id、operation（create / update / delete / archive）、trigger（auto / manual_retry / admin_withdraw / user_delete）、success、message、request_summary / response_summary（**已脱敏**）、duration_ms、created_at |
| sync_logs | `SyncLog` | 每次站点同步一条：trigger（scheduled / manual）、success、message、channel_count、disabled_count、used_quota、duration_ms |

枚举值都在 `constant/constant.go`。站点凭据：`Site.SetCredential(plain)` 加密写入，`PlainCredential()` 解密，`MaskedCredential()` 给界面显示；密钥由 `CRYPTO_SECRET` 经 SHA-256 派生，上线后不能更换。

## 4. 模块划分（后续任务）

### 4.1 账号与权限（已实现）
- **登录**：只有用户名 + 密码（bcrypt）。没有注册接口、2FA、Passkey、OAuth、访问令牌。会话机制沿用 new-api 新前端的契约：
  - `POST /api/user/login` → 建一条 `user_sessions` 记录，返回 `{access_token, token_type, access_expires_at, user, session}`；同时写 HttpOnly 的 refresh cookie（`keydispatch_refresh`，Path `/api/user/auth`，SameSite=Strict）和前端可读的提示 cookie `new_api_has_session`。
  - 之后的请求带 `Authorization: Bearer <access_token>`（JWT HS256，15 分钟，密钥由 `SESSION_SECRET` 派生）；token 只引用会话，角色和状态每次都从库里读。
  - `POST /api/user/auth/refresh` 用 refresh cookie 换新 access token；`POST /api/user/auth/logout` 撤销当前会话。会话 7 天有效。
  - 改密码（`PUT /api/user/self` 带 `original_password` + `password`）会让其他会话全部失效，当前会话返回新 token；管理员禁用用户、重置密码也会让该用户的会话失效（`users.auth_version` 自增）。
  - `SESSION_COOKIE_SECURE=true` 时 cookie 只走 HTTPS（生产经 HTTPS 访问时打开）。
- **登录失败限流**：同一用户名在窗口内失败 `LoginFailLimitCount` 次（默认 5）后锁定 `LoginFailLimitWindowMinutes` 分钟（默认 15）；同一 IP 上限是它的 4 倍。计数在 Redis，没有 Redis 时用进程内计数（只适合单实例）。
- **首个管理员**：库里没有管理员时，启动时用 `INITIAL_ADMIN_USERNAME` / `INITIAL_ADMIN_PASSWORD` 创建（幂等，有管理员后忽略）；代码里没有默认密码。
- **角色与权限**：两种角色，供应商（role 1）和管理员（role 10，库里的 100 也按管理员处理）。Casbin 模型和策略在 `service/authz/model.conf`、`service/authz/policy.csv`（embed 进二进制）：`g, admin, supplier` 让管理员继承供应商的全部权限。
  - 路由挂在 `router/api-router.go` 的 `auth` 组里（`middleware.UserAuth()` 未登录 401 + `middleware.Authorize()` 按策略校验 403）。**没有策略的路由对所有人 403**，新增接口要同时在 `policy.csv` 加一行。
  - 数据归属：`middleware.GetUserId(c)`、`GetUserRole(c)`、`IsAdmin(c)`；查询用 `model.DB.Scopes(middleware.OwnerScope(c))`（供应商只看 `owner_id` 是自己的行，管理员看全部）。
- **用户管理**（仅管理员）：`GET /api/user/`、`GET /api/user/search`（keyword / role / status / 分页 / 排序）、`GET /api/user/:id`、`POST /api/user/`（创建，默认供应商）、`PUT /api/user/`、`DELETE /api/user/:id`、`POST /api/user/manage`（enable / disable / promote / demote / delete）。不能对自己禁用、降级、删除；最后一个启用的管理员不能被删除、禁用或降级（事务内锁住管理员行再判断）；名下还有渠道的用户拒绝删除并提示先删渠道。删除是硬删除，用户名可以重新使用。
- **系统设置**（仅管理员）：`GET/PUT /api/option/`，只接受白名单里的键（`service/option.go`）：
  - 站点与品牌：`SystemName`、`Logo`、`ServerAddress`、`Footer`、`About`、`HomePageContent`、`Notice`、`HeaderNavModules`、`SidebarModulesAdmin`
  - 身份验证：`PasswordLoginEnabled`（固定 true，不能关）
  - 安全与限制：`LoginFailLimitCount`、`LoginFailLimitWindowMinutes`
  - 运维：`DefaultCollapseSidebar`
  - 公开接口：`/api/status`（品牌字段来自上面的设置，注册 / OAuth / Passkey 等开关固定 false）、`/api/notice`、`/api/about`、`/api/home_page_content`。

### 4.2 站点适配层
- `service/site/`：按 `Site.Type` 选适配器（`new-api`、`mangoglow`），统一接口：测试连接、创建 / 更新 / 删除（或禁用归档）远程渠道、拉取远程渠道状态和已用额度。
- 认证：api_key → `Authorization: Bearer <token>` + `New-Api-User: <credential_user_id>`；password → 登录拿 session，缓存在 Redis，过期自动重登。
- Base URL 规则解析：与前端 `web/src/features/kd/base-url-rule.ts` 同语法（`== null`、`==`、`!=`、`in`、`not in`、`matches`、`&&` 优先于 `||`、`true`；比较前去首尾空格和末尾 `/`）。
- 模板合并：供应商优先，模板只补 null / 空串字段（0 和 `default` 算已填），产出 merged_fields 及来源。

### 4.3 推送引擎、日志、同步、概括
- 渠道增删改、站点类型 / 规则 / 启停变化 → 重新评估每个 (channel, site) 的 PushRecord，异步执行远程调用，每次调用写 PushLog。
- 删除渠道：逐站点删除远程渠道，全部成功才删除本地；删除中的渠道冻结。
- gocron 按站点 sync_interval 回拉状态和已用额度，写 SyncLog；概括接口 `/api/kd/overview`。
- 接口约定见设计说明第 7 节（`/api/site/*`、`/api/channel/kd_meta`、`/api/channel/push_preview`、`/api/channel/:id/push`、`/api/channel/:id/kd_delete/*`、`/api/push_log/`）。

### 4.4 前端
- `web/` 来自 new-api `web/`（基线 new-api main `eb99ab1b4`）+ 原型补丁 `keyload-ui-v3-src.patch`；原型假后端（`src/mock`）、演示账号、boot-guard、hash 路由、设计说明页等原型专用代码已删除，全部请求走真实 `/api/*`。语言包、渠道图标（`@lobehub/icons`）、VChart 图表都恢复为 new-api 原实现。
- 业务代码：`src/features/kd/`（接口与类型 `api.ts`、查询 hooks `hooks.ts`、推送状态 / 预览 / 删除对话框 / 概括 / 推送日志、VChart 图表 `charts.tsx` + 纯函数 spec `lib/chart-spec.ts`、模板模式 `lib/template.ts`）、`src/features/sites/`。
- 接口字段按后端模型命名：站点 `type`、`auth_type`（`api_key` / `password`）、`credential_user_id`（数字）、`last_synced_at`、`last_sync_status`、`created_time`；模板 `channel_type`；推送记录 `remote_channel_id`、`last_pushed_at`、`used_quota`；推送日志 `operation`（create / update / delete / archive）、`trigger`（auto / manual_retry / admin_withdraw / user_delete）、`owner_id` / `owner_name`、`duration_ms`、`request_summary` / `response_summary`；同步记录 `trigger`（scheduled / manual）、`channel_count`、`disabled_count`、`duration_ms`。界面文案由前端按枚举值映射（`api.ts` 里的 `PUSH_LOG_ACTIONS` 等）。
- Base URL 规则解析器 `src/features/kd/base-url-rule.ts` 是纯函数：空规则按默认规则 `base_url == null`；语法错误返回 `{ key, params }`（i18n 键 + 插值），界面用 `t(key, params)` 显示。用例在 `src/features/kd/__tests__/base-url-rule.test.ts`，后端抽共享用例时可改成读同一份 fixture。
- 账号：只有用户名 + 密码登录（沿用 new-api 新前端的登录流程：`POST /api/user/login` 返回 auth bundle，`/api/user/auth/refresh` 续期，请求带 `Authorization: Bearer`）。注册、2FA、Passkey、OAuth、忘记密码等路由只做跳回 `/sign-in`；个人资料只有基本信息和改密码；系统设置「身份验证」只保留基本认证和机器人防护。
- i18n：业务文案的键是英文原文，补齐了 `en` 和 `zh`，其他语言由 `bun run i18n:sync` 用英文回退。
- Lint：`.oxlintrc.json` 的 overrides 把 new-api 上游代码已有的几类问题降为 warn（保持与上游一致、方便同步）；`src/features/kd`、`src/features/sites` 和所有我们改过的文件仍按 error 检查。新增或修改上游文件时，把它加进 overrides 里「我们的文件」列表。CI 的 lint 和前端测试都是阻塞的。
- 开发：`cd web && bun run dev`，`/api` 代理到 `VITE_REACT_APP_SERVER_URL`（默认 `http://localhost:3000`）。

## 5. 构建、测试、部署

| 命令 | 作用 |
|---|---|
| `make web` | `bun install` + `bun run build`，产物在 `web/dist` |
| `make backend` / `make build` | 构建 `./keydispatch`（embed `web/dist`；未构建前端时只有占位页） |
| `make test` | `go test ./...`（embedded PostgreSQL 首次会下载二进制并缓存到 `~/.embedded-postgres-go`） |
| `make lint` | gofmt + go vet + oxlint |
| `make compose-check` | `docker compose config` 校验 |
| `docker compose up -d --build` | app + postgres + redis（先 `cp .env.example .env` 改密码和密钥） |

测试写法：需要数据库的包在 `TestMain` 里 `testutil.StartPostgres()` 起一个 PG，测试里 `model.InitDB(dsn)`；需要 Redis 的测试调用 `testutil.StartRedis(t)`。参考 `model/main_test.go`。

CI（`.github/workflows/ci.yml`）：后端 gofmt / go vet / go build / go test；前端 bun install / build / typecheck / lint / test（全部阻塞）。
