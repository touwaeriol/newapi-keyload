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
  baseurlrule/     Base URL 规则解析（Parse / Eval / Check / Validate），与前端 base-url-rule.ts 同语法
  templatemerge/   按站点模板生成推送内容（模型 = 供应商 ∩ 接收清单，其余取模板；返回渠道和字段来源）
  siteadapter/     站点适配层（Adapter 接口 + 按站点类型注册；new-api、mangoglow 两种实现）
  push/            推送引擎（工作池 + 状态机）、删除流程、定时同步（gocron）、kd_meta / 站点 / 概括视图
testdata/          前后端共享的测试数据（base_url_rule_cases.json）
controller/        HTTP handler：解析参数 → 调 service → common.ApiSuccess / ApiError
router/            路由：api-router.go（/api/*）、web-router.go（SPA 托管）
middleware/        中间件：Recover、RequestId、UserAuth（登录）、Authorize（Casbin 路由权限）及取当前用户的辅助方法
testutil/          测试设施：StartPostgres（embedded PG）、StartRedis（miniredis）、fakesite（内存假远程站点：new-api / mangoglow）
tools/fakesite/    假远程站点的可执行程序（go run ./tools/fakesite），本地联调和体验用
tools/e2eserver/   e2e 用：内嵌 PostgreSQL + 测试密钥启动 ./keydispatch
e2e/               Playwright 端到端测试（make e2e，不进默认 CI）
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
| sites | `Site` | 推送目标：name、type（`new-api` / `mangoglow`）、base_url、auth_type（`api_key` / `password`）、credential（**AES-256-GCM 加密**，JSON 不输出）、credential_user_id（api_key 方式下发 `New-Api-User`）、login_username（password 方式）、user_id（创建者）、status（1 启用 / 2 停用）、sync_interval（分钟，0 关闭，默认 10 由 service 设）、last_synced_at、last_sync_status、remark、config（站点类型专属扩展配置 JSON，如 mangoglow 的 `{"security_gateway": {...}}`） |
| site_channel_types | `SiteChannelType` | 站点可接收的渠道类型：(site_id, channel_type) 唯一，base_url_rule（空 = `base_url == null`） |
| templates | `Template` | (site_id, channel_type) 唯一；attributes 为 JSON 文本，键同 new-api 渠道字段（group、models、model_mapping、priority、weight、tag、auto_ban、status_code_mapping、param_override、test_model、name_rule …） |
| channels | `Channel` | 字段对齐 new-api `model.Channel` 主要字段（type、key、models、group、base_url、model_mapping、priority、weight、tag、auto_ban、status_code_mapping、param_override、header_override、setting、settings、channel_info 多 Key 信息 …）+ owner_id、delete_state（0 正常 / 1 删除中 / 2 删除部分失败）、delete_reason。供应商只维护 type、name、key、base_url、models、tag、remark（及 other、openai_organization）；group、priority 等模板字段新版不再写入，旧数据推送时忽略 |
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
  - 站点与品牌：`SystemName`、`Logo`（控制台顶栏）、`Notice`（顶栏公告）。没有公开的首页 / 关于 / 法律页面，页脚、首页内容、关于、服务器地址、顶栏导航、侧边栏模块都不提供；`/api/status` 固定关闭全部顶栏导航链接
  - 身份验证：`PasswordLoginEnabled`（固定 true，不能关）
  - 安全与限制：`LoginFailLimitCount`、`LoginFailLimitWindowMinutes`
  - 运维：`DefaultCollapseSidebar`（用户没有 `sidebar_state` cookie 时默认折叠侧边栏）
  - 前端 `web/src/features/system-settings` 每个分区只渲染上面的键；增加设置项时前后端一起加，并确认保存后真的生效
  - 公开接口：`/api/status`（品牌字段来自上面的设置，注册 / OAuth / Passkey 等开关固定 false）、`/api/notice`；`/api/about`、`/api/home_page_content` 只返回空串（前端遗留页面不报错）。

### 4.2 站点适配层、规则解析、模板合并（已实现，t2）

**站点适配层 `service/siteadapter`**（推送引擎调用，不含 HTTP 接口）
- `Adapter` 接口：`TestConnection`、`CreateChannel`（`single` / `batch` / `multi_to_single`，返回远程渠道 ID 列表）、`UpdateChannel`（不改状态；Key 为空表示不改 Key）、`DeleteChannel`（返回 `deleted` 或 `archived`）、`EnableChannel` / `DisableChannel`、`GetChannel` / `ListChannels`（状态和 `used_quota`）、`CanDelete`。
- 构建：`cfg, _ := siteadapter.FromSite(site)`（解密凭据）→ `siteadapter.New(cfg, siteadapter.Options{})`。新增站点类型：实现 `Adapter`，在 `init()` 里 `siteadapter.Register(type, factory)`。
- 渠道字段：`siteadapter.PayloadFromChannel(&mergedChannel)` 把（合并后的）本地渠道转成远程请求体。
- 认证：`api_key` → `Authorization: Bearer <key>` + `New-Api-User: <id>`；`password` → `POST /api/user/login`，兼容旧版（session cookie + `data.id`）和新版（`data.access_token` + `data.user.id`），会话缓存在 Redis（`CRYPTO_SECRET` 加密，键 `keyload:site_session:<siteID>`；未启用 Redis 时用进程内存），过期或 401 时自动重新登录一次；站点改了地址、认证方式、账号或凭据以及删除站点时清掉缓存的会话，「测试连接」总是重新登录（不用缓存）；开启 2FA 的账号无法自动登录。
- 429：按 `Retry-After`（秒数或 HTTP 日期）等待，没有就指数退避 1s / 2s / 4s，最多重试 3 次，单次等待上限 2 分钟（`Options` 可调）。
- 错误：非 2xx 或 `success:false` 都返回 `*RemoteError{StatusCode, Code, Message}`，`Code` 是站点的错误码（如 `SECURITY_GATEWAY_REQUIRED`）。
- 推送日志：`rec := siteadapter.NewRecorder(); ctx = siteadapter.WithRecorder(ctx, rec)`，调用后 `rec.Calls()` 拿到每次 HTTP 调用（含重试和重新登录）；`RequestSummary()` / `ResponseSummary()` 已脱敏：`key`、`token` 等 JSON 字段保留首尾 4 位打码（多 Key 逐行打码），`password` 完全打码为 `********`，`Authorization`、`Cookie` 打码，站点凭据和会话原文在任何位置出现都会被替换，正文截断到 4 KB。
- **new-api**：`POST /api/channel/` 不返回新 ID，适配器在创建前记下该类型的最大 ID，创建后按 `id_sort=true&type=` 列出更新的渠道、按名称匹配得到 ID（同名并发创建时可能不准，数量不符时 `CreateResult.Warning` 会说明）；更新走 `PUT /api/channel/`（不带 `status`，new-api 会拒绝）；启停走 `POST /api/channel/:id/status`；删除走 `DELETE /api/channel/:id`。
- **mangoglow**（依据兼容性报告）：创建时顶层带 `security_gateway`（默认 `mode=random, request_type=distill, request_region=intl, proxy_address="", static=false, timeline=SHORT`，可用站点 `config` 的 `security_gateway` 按键覆盖）和 `request_id`（UUID，429 重试时不变）；202 响应里有 `ids` / `items[].channel_id` 就直接用，否则轮询 `GET /api/channel/security_gateway/batch/:batch_id` 直到 `terminal_count == total`（默认每 2 秒、最长 60 秒）；被拒绝的条目返回错误。创建时的 `status` 会被站点忽略，所以要求禁用时创建后再 `lifecycle disable`。更新：敏感字段（type、key、openai_organization、param_override、header_override、setting、settings、other）走 `PUT /:id/sensitive-config`，其余字段走普通 `PUT /api/channel/`。**注意：兼容性报告里普通 PUT 在真实站点上一直返回 `Invalid parameters`，原因未查明**，此时 `UpdateChannel` 返回错误，可用 `siteadapter.IsInvalidParams(err)` 识别。启停、删除都走 `POST /:id/lifecycle`：删除 = `disable` + `archive`（`DeleteOutcomeArchived`，已归档则不再调用）；启用已归档渠道 = `restore` + `enable`。读回的 key 为空串，很多字段为 null，状态 4 = 已归档。

**Base URL 规则 `service/baseurlrule`**
- `Parse(rule)`（语法错误信息与前端一字不差）→ `rule.Eval(baseURL *string)`；`Check(rule, baseURL)`、`Validate(rule)` 是快捷方法。空规则等于 `base_url == null`。
- `matches` 用 `dlclark/regexp2` 的 ECMAScript 模式（与前端 JavaScript 正则一致），单次匹配超时 100 ms，超时视为不匹配。
- 用例表 `testdata/base_url_rule_cases.json` 同时被 Go 测试和 `web/src/features/kd/__tests__/base-url-rule.test.ts` 读取；错误用例里 `error_key` / `error_params` 是前端的 i18n 键和插值，`error` 是 Go 的报错，必须等于该键在 `zh.json` 里的译文（前端测试会核对），所以改报错文案时 Go、`zh.json`、用例表三处一起改。改语法时两边一起改、一起加用例。

**推送内容 `service/templatemerge`**
- `attrs, _ := templatemerge.ParseAttributes(template.Attributes)` → `res, err := templatemerge.Merge(&channel, attrs)`（没有模板传 nil）。
- 分工：供应商提供连接（type、name、key、base_url、other、openai_organization）、模型、标签、备注；模板决定 group（必填）、model_mapping、priority、weight、test_model、auto_ban、status_code_mapping、param_override、header_override，模板没填的推 nil（远程默认）；渠道上旧版本留下的这些字段忽略，渠道级 setting / settings 不推。标签供应商优先，空时用模板的。
- 模型：`AcceptedModels(渠道 models, 模板 models)` = 供应商模型里被接收清单接受的（保持供应商顺序、去重）；清单留空全收，`xxx*` 前缀通配（`ValidateAcceptedModels` 校验 `*` 只能在末尾），其余精确匹配，区分大小写（与 new-api 模型名一致）。模型映射原样推送，不按交集裁剪（new-api 只在请求模型命中映射键时使用映射，多余的键不报错）。
- 错误：`ErrNoGroup`（没有模板或分组为空，「站点未配置分组」）、`ErrNoAcceptedModels`（交集为空，「没有该站点接收的模型」）——推送引擎把这两种当作「跳过」，和 Base URL 规则不符同样处理；`ErrNoModels`（旧渠道没有模型）→ 推送失败。
- `res.Channel` 是推送用的渠道（不修改入参）；`res.Fields` 是每个字段的值和来源（`intersect` 模型 / `template` / `supplier` 标签 / `empty`），`res.FieldsJSON()` 存 `PushRecord.MergedFields`。
- 模板里的 `name_rule`（命名规则）目前不参与推送，渠道名称由供应商填写。

### 4.3 推送引擎、日志、同步、概括（已实现，t18）

**推送引擎 `service/push`**（`push.Default`，main 里 `Start()` + `Recover()`）
- 执行模型：进程内工作池（4 个 worker）+ 每个 (渠道, 站点) 一把锁，同一对永远串行，不会并发重复创建。每个任务在锁内重新读库（渠道、站点、可接收类型与规则、模板、推送记录）再决定动作，所以任务是幂等的：重复或乱序的任务会收敛到同一状态；远程只在合并后的请求体（含 Key 和期望启停状态）的哈希 `PushRecord.PayloadHash` 变化、或有「待同步」时才调用。**为什么不用 Redis 队列**：平台是单实例部署，所有状态都在 PostgreSQL；重启时 `Recover()` 会把停在「待推送 / 推送中」的记录重新入队，进程内队列已足够，少一个外部依赖。
- 单个 (渠道, 站点) 的决策（`reconcile`，对应设计说明 §4）：
  1. 渠道删除中 / 删除部分失败 → 冻结，不动；记录已被管理员撤回 → 只有管理员「重新推送」才处理；
  2. 站点不再接收该类型 → 有远程渠道就删除（归档型站点为禁用并归档，保留远程 ID），否则删掉记录；
  3. 站点停用 → 已推送的保持不变，渠道有修改时标「待同步」；其余标「已跳过：站点已停用」；
  4. base_url 不满足规则 → 有远程渠道就删除 / 归档，状态「已跳过：不符合站点规则：…」；
  5. 站点没有该类型的分组（`ErrNoGroup`）或没有接收的模型（`ErrNoAcceptedModels`）→ 与第 4 步相同处理（`skipSite`），原因「站点未配置分组」/「没有该站点接收的模型」；
  6. 否则按模板生成推送内容（`templatemerge`）后推送：没有远程渠道就创建（多 Key 渠道用 multi_to_single），有就更新；远程已归档的先 `EnableChannel`（恢复 + 启用）再更新，沿用原远程 ID；本地启停变化时同步远程启停。渠道没有模型（旧数据）→ 「失败」并写明原因。
- 触发：渠道创建 / 编辑 / 启停 / 批量标签 → `ChannelSaved`（接收该类型的站点 + 已有记录的站点）；站点启停、可接收类型 / 规则 / 分组、认证、地址变化以及模板保存 → `SiteChanged`（该站点所有相关渠道；请求体哈希不变的不会调用远程）。失败记录不自动重试。
- 手动：`POST /api/channel/:id/push {site_id?}` 同步执行重试（不带 site_id 时重试所有未推送成功的）；被撤回的记录只有管理员能重新推送。`DELETE /api/channel/:id/push/:siteId`（管理员）撤回：删除 / 归档远程渠道，记录标「已撤回」，不再参与自动推送。
- 删除：`kd_delete/start`（冻结渠道，返回有远程渠道的站点）→ 每个站点 `kd_delete/site`（new-api 删除；mangoglow 只能禁用归档，返回失败并说明）→ `kd_delete/finish`（没有远程渠道剩余才删本地，否则「删除部分失败」）。`DELETE /api/channel/:id` 和 `POST /api/channel/batch` 在服务端跑同样的流程，有站点失败就返回错误并保留本地渠道。冻结的渠道拒绝编辑、启停、批量标签、重试、重新推送。
- 日志：每次远程 HTTP 调用（含重试、重新登录、mangoglow 的查询 / 轮询）写一条 `PushLog`，操作 create / update / delete / archive，触发方式 auto / manual_retry / admin_withdraw / user_delete，请求 / 响应摘要已脱敏。
- 同步：gocron 每分钟检查一次，站点启用且 `sync_interval > 0` 且距上次同步已满间隔就同步；也可以 `POST /api/site/:id/sync` 手动同步（站点停用时拒绝）。同步分页拉取远程渠道，更新每条记录的远程状态和 `used_quota`（渠道 `used_quota` = 各站点之和）；平台希望启用但远程不是启用（且不是归档）就标「被站点禁用」；远程渠道不存在时记在记录的远程状态说明里；写 `SyncLog`。

**接口**（全部在 `UserAuth + Authorize` 下，策略见 `service/authz/policy.csv`）
| 接口 | 权限 | 说明 |
|---|---|---|
| `GET /api/channel`、`/api/channel/`、`/api/channel/search` | 供应商（只看自己的） | new-api 契约：`p`、`page_size`、`keyword`、`model`、`group`、`status`（enabled / disabled）、`type`、`tag`、`sort_by` / `sort_order`、`id_sort`；管理员可加 `owner_id`；返回 `{items, total, page, page_size, type_counts}`，不返回 key |
| `GET /api/channel/:id` | 供应商 | 不返回 key |
| `POST /api/channel` | 供应商 | `{mode: single / batch / multi_to_single, multi_key_mode, batch_add_set_key_prefix_2_name, channel}`，返回 `{ids}`，渠道归当前用户 |
| `PUT /api/channel/` | 供应商 | 只改请求里出现的字段（`null` 表示清空），key 为空表示不改；多 Key 渠道 `key_mode: append` 追加 |
| `POST /api/channel/:id/status`、`/api/channel/status/batch` | 供应商 | `{status: 1 / 2}` |
| `POST /api/channel/batch/tag`、`POST /api/channel/batch`、`DELETE /api/channel/:id` | 供应商 | 批量标签 / 批量删除 / 删除 |
| `GET /api/channel/kd_meta`、`GET /api/channel/push_preview` | 供应商 | 推送状态（含合并字段及来源、远程状态、待同步、已用额度、删除状态）、推送预览 |
| `POST /api/channel/:id/push`、`POST /api/channel/:id/kd_delete/{start,site,finish}` | 供应商 | 手动重试、删除流程 |
| `DELETE /api/channel/:id/push/:siteId` | 管理员 | 撤回 |
| `GET /api/push_log/` | 供应商（只看自己的） | `p`、`page_size`、`keyword`、`site_id`、`owner_id`（管理员）、`operation`、`trigger`、`result`（success / failed）、`start_timestamp`、`end_timestamp`；另返回 `stats{total, success}` |
| `GET /api/kd/overview`、`GET /api/kd/site_names` | 供应商（概括只算自己的） | 概括、站点名列表 |
| `/api/site/*` | 管理员 | `GET/POST/PUT /api/site/`（PUT 只改出现的字段，凭据留空表示不改；`channel_types` / `type_rules` / `type_groups` 保存前校验规则语法和分组必填，模板随类型同步创建 / 删除）、`GET/DELETE /api/site/:id`、`POST /api/site/test`、`POST /api/site/:id/test`、`POST /api/site/:id/sync`、`GET /api/site/:id/sync_logs`、`GET /api/site/templates`、`POST/PUT /api/site/:id/template`、`DELETE /api/site/:id/template/:tid` |

- 站点凭据：`api_key` 方式提交 `credential` + `credential_user_id`，`password` 方式提交 `login_username` + `password`；响应只有 `credential_masked` / `password_masked`。删除站点会同时删除它的可接收类型、模板、推送记录、推送日志和同步记录，远程渠道不动。
- 模板：前端提交平铺字段（`channel_type`、`group`、`models`、`priority`…），存进 `Template.Attributes`；每个站点每种可接收类型恰好一个（勾选类型时随 `type_groups` 创建，取消勾选时删除，`DELETE` 接口拒绝），`group` 必填，`models` 是接收模型清单；编辑时不能换类型。保存后 `SiteChanged` 重新评估。
- 渠道：`POST/PUT /api/channel/` 的 `models` 必填（去空格去重后为空 → HTTP 400），只写入供应商字段（`service.clearTemplateFields` 清掉模板字段），其余字段忽略不报错。
- 未实现的 new-api 渠道接口（`/test`、`/tag/*`、`/update_balance`、`/fetch_models`、`/upstream_updates/*` 等）没有路由和策略，访问返回 403 / 404，前端已去掉对应入口。`/api/channel/models`、`/api/group/` 等只读兼容接口在 `controller/compat.go`，按 `model.ScopeOwnedBy` 只返回调用者自己渠道里的值。

### 4.4 前端
- `web/` 来自 new-api `web/`（基线 new-api main `eb99ab1b4`）+ 原型补丁 `keyload-ui-v3-src.patch`；原型假后端（`src/mock`）、演示账号、boot-guard、hash 路由、设计说明页等原型专用代码已删除，全部请求走真实 `/api/*`。语言包、渠道图标（`@lobehub/icons`）、VChart 图表都恢复为 new-api 原实现。
- 业务代码：`src/features/kd/`（接口与类型 `api.ts`、查询 hooks `hooks.ts`、推送状态 / 预览 / 删除对话框 / 概括 / 推送日志、VChart 图表 `charts.tsx` + 纯函数 spec `lib/chart-spec.ts`、模板模式 `lib/template.ts`）、`src/features/sites/`。
- 接口字段按后端模型命名：站点 `type`、`auth_type`（`api_key` / `password`）、`credential_user_id`（数字）、`last_synced_at`、`last_sync_status`、`created_time`；模板 `channel_type`；推送记录 `remote_channel_id`、`last_pushed_at`、`used_quota`；推送日志 `operation`（create / update / delete / archive）、`trigger`（auto / manual_retry / admin_withdraw / user_delete）、`owner_id` / `owner_name`、`duration_ms`、`request_summary` / `response_summary`；同步记录 `trigger`（scheduled / manual）、`channel_count`、`disabled_count`、`duration_ms`。界面文案由前端按枚举值映射（`api.ts` 里的 `PUSH_LOG_ACTIONS` 等）。
- Base URL 规则解析器 `src/features/kd/base-url-rule.ts` 是纯函数：空规则按默认规则 `base_url == null`；语法错误返回 `{ key, params }`（i18n 键 + 插值），界面用 `t(key, params)` 显示。与 Go 后端共用的用例表见 `testdata/base_url_rule_cases.json`（`__tests__/base-url-rule.test.ts` 是唯一的规则测试文件）。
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

测试写法：需要数据库的包在 `TestMain` 里 `testutil.StartPostgres()` 起一个 PG，测试里 `model.InitDB(dsn)`；需要 Redis 的测试调用 `testutil.StartRedis(t)`。参考 `model/main_test.go`。需要远程站点的测试用 `httptest.NewServer(fakesite.New(fakesite.Config{...}))`（`testutil/fakesite`，与 `tools/fakesite` 同一份实现），不要另写假站点。

CI（`.github/workflows/ci.yml`）：后端 gofmt / go vet / go build / go test；前端 bun install / build / typecheck / lint / test（全部阻塞）。
