# KeyDispatch · 上 key 渠道分发平台

供应商把渠道（上游 Key）录入本平台，平台按管理员配置的站点规则，自动把渠道推送（创建、更新、删除）到远程 new-api 类站点，并定时回拉远程渠道的状态和已用额度。

- 后端：Go + Gin + GORM + PostgreSQL + Redis，权限用 Casbin，定时任务用 gocron
- 前端：沿用 new-api 的前端（React 19 + Rsbuild + Base UI + Tailwind），只改菜单和业务字段；生产构建打进 Go 二进制
- 详细设计：[docs/architecture.md](docs/architecture.md)（目录结构、数据模型、各模块约定）

> 本仓库为私有仓库，不附带开源许可证。

## 目录

- [功能和角色](#功能和角色)
- [架构简图](#架构简图)
- [本地开发](#本地开发)
- [端到端测试](#端到端测试)
- [用 fakesite 在本地体验推送](#用-fakesite-在本地体验推送)
- [Docker Compose 部署](#docker-compose-部署)
- [环境变量](#环境变量)
- [配置站点](#配置站点)
- [推送规则与接口](#推送规则与接口)
- [扩展新的站点类型](#扩展新的站点类型)
- [CI](#ci)
- [安全约定](#安全约定)

## 功能和角色

| | 供应商 | 管理员（供应商的超集） |
|---|---|---|
| 概括 | 只看自己的渠道 | 全平台 |
| 渠道 | 只看、只改自己的渠道 | 全部渠道，多「所属用户」列和筛选 |
| 推送详情 | 查看结果和合并后的字段，重试，重试删除 | 另可「从站点撤回」「重新推送」 |
| 使用日志（推送 / 同步日志） | 只含自己的渠道 | 全平台 |
| 用户管理、站点管理、系统设置 | 不可见（接口返回 403） | ✓ |

- **账号**：只有用户名 + 密码登录。没有自助注册，供应商账号由管理员在「用户管理」里创建；没有 2FA、Passkey、OAuth、访问令牌。首个管理员由环境变量创建（见[环境变量](#环境变量)）。
- **渠道**：沿用 new-api 的渠道表单，但供应商只填类型、名称、密钥（三种 Key 模式：单个、批量 = 每个 Key 一个渠道、多 Key 聚合 = 一个渠道多个 Key）、API 地址、模型（必填）、标签、备注；某些类型自带的连接参数（如 Vertex 区域、OpenAI 组织）也在基础信息里。分组、模型映射、优先级、权重等高级设置只在站点模板里配置。
- **自动推送**：保存渠道后，平台把它推送到所有「接收该渠道类型、启用、base_url 满足规则、配置了分组、并且接收它至少一个模型」的站点；每个站点只推它接收的模型，分组等字段取站点模板。不做人工审核。
- **删除**：逐站点删除远程渠道，全部删除成功后才删除本地渠道；有站点失败时本地渠道保留为「删除部分失败」，可以重试删除。
- **状态回拉**：按站点的同步间隔（默认 10 分钟，可关闭）回拉远程渠道状态和已用额度，也可以手动「立即同步」。已用额度只做展示，不设上限。
- **系统设置**（仅管理员）只有四个分区：站点与品牌（系统名称、Logo、公告）、身份验证（密码登录，固定开启）、安全与限制（登录失败限制）、运维（默认折叠侧边栏）。

## 架构简图

```
 浏览器（web/，new-api 前端 + KeyDispatch 页面）
    │  Authorization: Bearer <access token>；refresh cookie 只用于 /api/user/auth/*
    ▼
 Gin 路由 router/ ── middleware：UserAuth（登录，401）→ Authorize（Casbin 路由权限，403）
    │
 controller/ ──► service/
                  ├─ 账号、会话、登录限流、系统设置
                  ├─ authz/          Casbin 模型和策略（model.conf / policy.csv）
                  ├─ baseurlrule/    Base URL 规则解析（与前端同语法）
                  ├─ templatemerge/  按站点模板生成推送内容（模型取交集）
                  ├─ siteadapter/    站点适配层：new-api、mangoglow ──HTTP──► 远程站点
                  └─ 推送引擎、日志、定时同步、概括
    │
 model/（GORM）──► PostgreSQL        Redis：登录失败计数、远程站点登录会话缓存
```

分层：`router → controller → service → model`。接口统一返回 `{"success": bool, "message": string, "data": any}`，业务错误也是 HTTP 200 + `success=false`（与 new-api 前端一致）；未登录 401，无权限 403。

## 本地开发

依赖：Go（版本见 `go.mod`）、Bun 1.4+、PostgreSQL 16、Redis 7（可选，不配时用进程内计数和缓存，只适合单实例）。

### 起数据库

```bash
docker run -d --name keyload-pg -e POSTGRES_USER=keyload -e POSTGRES_PASSWORD=keyload_dev \
  -e POSTGRES_DB=keyload -p 5432:5432 postgres:16-alpine
docker run -d --name keyload-redis -p 6379:6379 redis:7-alpine   # 可选
```

### 后端

```bash
export SQL_DSN='postgres://keyload:keyload_dev@localhost:5432/keyload?sslmode=disable'
export REDIS_CONN_STRING='redis://localhost:6379/0'      # 可选
export SESSION_SECRET='dev-only-session-secret-change-me'
export CRYPTO_SECRET='dev-only-crypto-secret-change-me'
export INITIAL_ADMIN_USERNAME=admin
export INITIAL_ADMIN_PASSWORD='dev-admin-password'
go run .                                                  # 监听 :3000，启动时自动迁移表结构
```

`make build` 会先构建前端再把 `web/dist` 打进二进制 `./keydispatch`；只跑 `go run .` 而没构建前端时，非 `/api` 路径返回一个占位页。

### 前端

```bash
cd web
bun install
bun run dev          # 开发服务器，/api 代理到 VITE_REACT_APP_SERVER_URL（默认 http://localhost:3000）
```

新增或改动路由后先 `bun run build`（会重新生成 `src/routeTree.gen.ts`），再 `bun run typecheck`。前端规范见 `web/AGENTS.md`。

### 测试和检查

| 命令 | 作用 |
|---|---|
| `make test` / `go test ./...` | 后端测试。需要数据库的包用内嵌 PostgreSQL（首次运行下载二进制，缓存在 `~/.embedded-postgres-go`），Redis 用 miniredis，不需要手动起服务 |
| `make lint` | `gofmt -l` + `go vet ./...` + 前端 oxlint |
| `cd web && bun run typecheck` | 前端类型检查 |
| `cd web && bun run lint` | 前端 oxlint |
| `cd web && bun run test` | 前端 vitest（含与 Go 共用 `testdata/base_url_rule_cases.json` 的规则用例） |
| `make compose-check` | `docker compose --env-file .env.example config -q` |
| `make fakesite` | 启动本地假站点（见下一节），参数用 `FAKESITE_*` 环境变量传 |
| `make e2e` | Playwright 端到端测试，见[端到端测试](#端到端测试)；不在默认 CI 里 |

### 端到端测试

`e2e/` 是 Playwright 测试（Chromium），对真实的后端 + 打包进二进制的前端运行，不在默认 CI 里（耗时、需要下载浏览器）。

```bash
make e2e
# 等价于：make build && cd e2e && bun install --frozen-lockfile && bun x playwright install chromium && bun run test
```

- 默认由 Playwright 启动 `tools/e2eserver`：起一个内嵌 PostgreSQL（每次都是全新数据库，不需要 docker 和 Redis），再用测试专用的随机密钥启动 `./keydispatch`，初始管理员 `admin` / `e2e-admin-password`（仅测试用），监听 `127.0.0.1:3399`（`E2E_PORT` 可改）。所以跑之前要先 `make build`，改了前端或后端都要重新构建。
- 对已经在跑的实例测试（例如本机的 docker compose）：`cd e2e && E2E_BASE_URL=http://127.0.0.1:3000 E2E_ADMIN_PASSWORD=<初始管理员密码> bun run test`。用例会创建账号（用户名带随机后缀）并修改公告和登录失败限制，不要对生产实例跑。
- 失败时的截图和 trace 在 `e2e/test-results/`，报告用 `cd e2e && bun x playwright show-report` 打开。
- 已覆盖：`/sign-up` 跳回登录页、密码错误被拒、管理员登录 / 刷新页面保持登录 / 登出、管理员创建供应商并用它登录、供应商访问用户管理 / 站点管理 / 系统设置跳到 403（接口也返回 403）、个人资料改密码后旧密码失效、系统设置四个分区能打开、保存公告和登录失败限制后刷新仍在。
- 加用例：放在 `e2e/tests/*.spec.ts`，公共步骤（登录、登出、用接口建账号）在 `e2e/tests/helpers.ts`；界面按英文文案定位（配置里 `locale: 'en-US'`）。渠道 / 站点 / 推送流程可以配合 `tools/fakesite` 起假站点来写。

## 用 fakesite 在本地体验推送

`tools/fakesite` 是一个内存里的假远程站点，模拟 new-api 和 mangoglow 的管理接口（创建、更新、启停、删除或归档、列表），重启即清空。站点适配层的测试用的也是同一份实现（`testutil/fakesite`）。

下面的凭据都是**示例值**，只用于本地假站点：

```bash
# 原版 new-api 行为，API Key + 用户 ID
go run ./tools/fakesite -type newapi -addr 127.0.0.1:4000 -api-key sk-fake-admin-key -user-id 1

# mangoglow 行为（创建需安全网关参数、异步批次、删除只能禁用并归档），账号密码
go run ./tools/fakesite -type mangoglow -addr 127.0.0.1:4001 -username root -password fake-site-password -user-id 1
```

| 参数 | 环境变量 | 说明 |
|---|---|---|
| `-type` | `FAKESITE_TYPE` | `newapi`（默认）或 `mangoglow` |
| `-addr` | `FAKESITE_ADDR` | 监听地址，默认 `127.0.0.1:4000` |
| `-api-key` | `FAKESITE_API_KEY` | 接受的 `Authorization: Bearer <key>`；留空则不能用 API Key 认证 |
| `-user-id` | `FAKESITE_USER_ID` | 要求的 `New-Api-User` 请求头，默认 1 |
| `-username` / `-password` | `FAKESITE_USERNAME` / `FAKESITE_PASSWORD` | 账号密码认证；留空则不能登录 |
| `-login-style` | `FAKESITE_LOGIN_STYLE` | 登录响应格式：`cookie`（旧版 new-api，session cookie）或 `token`（新版，access_token） |

体验步骤：

1. 按[本地开发](#本地开发)启动平台，用初始管理员登录。
2. 「站点管理」→ 新增站点：类型 `new-api`，地址 `http://127.0.0.1:4000`，认证方式选「API Key + 用户 ID」，填 `sk-fake-admin-key` 和 `1`，点「测试连接」。
3. 站点详情 →「可接收渠道类型与规则」勾选 OpenAI 等类型，并为每个类型选择分组（必填，可输入任意分组名，如 `default`）；规则留空 = `base_url == null`。需要限制模型时，在「模板」里编辑该类型的「接收模型」。
4. 「用户管理」创建一个供应商，换供应商登录，新建渠道（填模型，API 地址留空）。保存后在渠道列表的「站点推送状态」里能看到推送结果，推送日志里能看到每次远程调用（已脱敏）。
5. 用 curl 直接查看假站点里的渠道：

   ```bash
   curl -s -H 'Authorization: Bearer sk-fake-admin-key' -H 'New-Api-User: 1' \
     'http://127.0.0.1:4000/api/channel/?p=1&page_size=20'
   ```

平台用 Docker Compose 跑在容器里时，容器里的 `127.0.0.1` 不是宿主机：fakesite 用 `-addr 0.0.0.0:4000` 启动，站点地址填宿主机在 Docker 网络里的地址（如 Docker Desktop 的 `http://host.docker.internal:4000`）。

## Docker Compose 部署

`docker-compose.yml` 包含 app（多阶段构建：bun 构建前端 → Go 编译）、PostgreSQL 16、Redis 7，数据保存在命名卷 `pg_data`、`redis_data`。

```bash
cp .env.example .env    # 修改所有 change_me_* 值：数据库 / Redis 密码、SESSION_SECRET、CRYPTO_SECRET、INITIAL_ADMIN_PASSWORD
docker compose up -d --build
docker compose ps        # app / postgres / redis 都应为 healthy（app 的健康检查请求 /api/status）
docker compose logs -f app   # 首次启动应看到：initial admin "admin" created
```

生成随机密钥可以用 `openssl rand -hex 24`。首次构建要下载 bun / Go 依赖，耗时数分钟。

- 默认监听 `http://localhost:3000`（`PORT` 改宿主机端口）。数据库和 Redis 不对外暴露端口。
- 首次启动时用 `INITIAL_ADMIN_USERNAME` / `INITIAL_ADMIN_PASSWORD` 创建第一个管理员；之后有管理员就忽略，可以一直留着。登录后请在个人资料里修改密码。
- 放在 HTTPS 反向代理后面时，把 `SESSION_COOKIE_SECURE` 设为 `true`。
- 升级：`git pull && docker compose up -d --build`，表结构在启动时自动迁移。
- 备份数据库：`docker compose exec postgres pg_dump -U keyload keyload > backup.sql`（用户名、库名按 `.env` 里的 `POSTGRES_USER` / `POSTGRES_DB`）。
- `CRYPTO_SECRET` 一旦上线不能更换，否则已保存的站点凭据无法解密；请和数据库一起备份。

## 环境变量

完整示例见 `.env.example`（只有占位值）。

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `SQL_DSN` | ✓ | — | PostgreSQL DSN，如 `postgres://user:pass@host:5432/db?sslmode=disable`。Compose 会用 `POSTGRES_*` 自动拼出 |
| `POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB` | Compose 用 | `keyload` / — / `keyload` | Compose 里 postgres 容器的账号和库名 |
| `REDIS_CONN_STRING` | | 空 | `redis://[:password@]host:6379/0`。留空不启用 Redis：登录失败计数和远程站点登录会话改用进程内存，只适合单实例 |
| `REDIS_PASSWORD` | Compose 用 | — | Compose 里 redis 容器的密码 |
| `SESSION_SECRET` | ✓ | — | 登录会话签名密钥（access token、refresh cookie 的 HMAC 都由它派生）。随机长字符串；更换后所有人需要重新登录 |
| `CRYPTO_SECRET` | ✓ | — | 站点凭据加密密钥（AES-256-GCM，密钥为它的 SHA-256），也用于加密 Redis 里缓存的远程站点会话。随机长字符串；**上线后不能更换** |
| `SESSION_COOKIE_SECURE` | | `false` | `true` 时登录 cookie 只走 HTTPS。经 HTTPS 访问的生产环境应设为 `true`；本地用 http 访问时保持 `false` |
| `INITIAL_ADMIN_USERNAME` | | 空 | 库里没有管理员时，启动时创建的第一个管理员用户名（1–20 个字符，不含空白） |
| `INITIAL_ADMIN_PASSWORD` | | 空 | 第一个管理员的密码（8–72 个字符）。代码里没有默认密码，不填就不会创建，日志会提示 |
| `PORT` | | `3000` | 监听端口 |
| `GIN_MODE` | | `release` | Gin 运行模式（`debug` / `release`） |
| `DEBUG` | | `false` | `true` 时打印请求日志和 SQL |
| `SYNC_ENABLED` | | `true` | 是否运行定时同步（回拉远程渠道状态和已用额度） |
| `SQL_MAX_IDLE_CONNS` / `SQL_MAX_OPEN_CONNS` / `SQL_MAX_LIFETIME` | | `10` / `50` / `60` | 数据库连接池（`SQL_MAX_LIFETIME` 单位秒） |
| `TZ` | | `Asia/Shanghai` | Compose 里容器时区 |

## 配置站点

站点是推送目标，在「站点管理」里由管理员维护。

### 站点类型

| 类型 | 说明 |
|---|---|
| `new-api` | 原版 new-api。创建接口不返回新 ID，平台按名称在新建的渠道里查出 ID；删除是真删除 |
| `mangoglow` | new-api 定制版。创建必须带安全网关参数，异步返回批次；**远程渠道不能删除，只能禁用并归档**，所以推送过它的本地渠道删除时会停在「删除部分失败」，需要站点管理员在后台硬删除后再重试 |

### 两种认证方式

| 认证方式 | 填写 | 请求方式 |
|---|---|---|
| API Key + 用户 ID | 远程站点管理员的访问令牌、该管理员的用户 ID | 每个请求带 `Authorization: Bearer <令牌>` 和 `New-Api-User: <用户 ID>` |
| 账号密码 | 远程站点管理员的用户名和密码 | 平台调用 `POST /api/user/login` 拿到会话（兼容旧版 session cookie 和新版 access token），会话加密缓存在 Redis，过期或返回 401 时自动重新登录一次。开启了 2FA 的账号无法自动登录 |

凭据在数据库里加密存储，界面上只显示掩码；两种方式都可以在保存前「测试连接」。

### 可接收渠道类型和 Base URL 规则

站点详情 →「可接收渠道类型与规则」：勾选站点接收的渠道类型，每个类型一条规则。渠道的 API 地址（base_url）不满足规则时，该站点被跳过并显示原因。**规则留空等于默认规则 `base_url == null`**（必须留空，使用官方地址）。

| 写法 | 含义 |
|---|---|
| `base_url == null` | 留空（空白也算空） |
| `base_url == "https://a.example"` / `base_url != "..."` | 等于 / 不等于 |
| `base_url in ["https://a.example", "https://b.example"]` | 是其中之一 |
| `base_url not in [...]` | 不是其中任何一个 |
| `base_url matches "正则"` | 符合正则（JavaScript 语法） |
| `&&` / `\|\|` | 并且 / 或者；`&&` 优先级更高，不支持括号 |
| `true` | 不限制 |

比较前会去掉首尾空格和末尾的 `/`。示例：`base_url == null || base_url matches "^https://relay\.[a-z0-9-]+\.example$"`。前端输入时实时校验语法，并可以用多个地址试跑。

### 分组、模板和推送字段

每个可接收类型有且只有一个模板：勾选类型时必须选择分组（可多选，推给 new-api 时用逗号拼接），模板随类型一起创建，取消勾选类型时一起删除，不能单独删除。

| 谁来填 | 字段 |
|---|---|
| 供应商（渠道表单） | 类型、名称、密钥、API 地址（base_url）、模型（必填）、标签、备注；类型自带的连接参数（`other`、`openai_organization`） |
| 站点模板 | 分组（必填）、接收模型、模型映射、优先级、权重、测试模型、自动禁用、状态码映射、参数覆盖、请求头覆盖 |

- **推送的模型 = 供应商填的模型 ∩ 模板的「接收模型」清单**，保持供应商填写的顺序并去重。清单留空 = 该类型的模型全收；以 `*` 结尾的条目按前缀匹配（如 `gpt-4o-*`，`*` 只能在末尾），其余要完全一致。和 new-api 的模型名一样**区分大小写**。
- 分组、模型映射、优先级等一律取模板的值（模板没填就不传，由远程站点用默认值）；渠道上旧版本留下的这些字段推送时忽略。标签用供应商填的，供应商没填时用模板的。模型映射原样带上，不按交集裁剪：new-api 只在请求的模型命中映射键时才用映射，映射里有渠道未启用的模型不会报错。
- **交集为空**时跳过该站点，原因「没有该站点接收的模型」；**站点没有配置分组**（旧数据）时跳过，原因「站点未配置分组」。两种情况和 Base URL 规则不符同样处理：已推送过的删除远程渠道（归档型站点禁用并归档，保留远程 ID），重新符合后自动恢复。
- 供应商改模型、管理员改接收模型 / 分组 / 其他模板字段、改可接收类型或规则，都会触发重新评估并同步到远程。
- 推送详情里能看到每个推送字段的值和来源：模型为「供应商 ∩ 站点接收」，其余为「模板」（标签可能是「供应商」）。

### mangoglow 的安全网关参数

mangoglow 创建渠道时请求体顶层必须带 `security_gateway`。平台默认发送：

```json
{"mode": "random", "request_type": "distill", "request_region": "intl", "proxy_address": "", "static": false, "timeline": "SHORT"}
```

需要改某几项时，在站点的扩展配置（`sites.config`，JSON）里按键覆盖，没写的键保留默认值：

```json
{"security_gateway": {"timeline": "LONG", "request_region": "cn"}}
```

同时每次创建会带一个 `request_id`（UUID，429 重试时不变），返回 202 后平台轮询 `GET /api/channel/security_gateway/batch/:batch_id` 直到批次完成（默认每 2 秒一次，最长 60 秒）。

## 推送规则与接口

推送规则（详见设计说明第 4、8 节）：

1. 渠道保存后推送到所有接收该类型、启用、满足 Base URL 规则、配置了分组并接收它至少一个模型的站点；站点停用、规则不满足、未配置分组、没有接收的模型时标「已跳过」并写明原因。
2. 渠道编辑后同步到已推送的站点；改了 base_url 或模型会重新校验：新符合的站点自动推送，不再符合的删除远程渠道（mangoglow 为禁用并归档）。
3. 管理员修改站点的可接收类型、规则、分组、模板、启停后，平台重新评估该站点的全部渠道；停用站点只暂停推送和同步，不删除已推送的远程渠道。
4. 推送失败可以手动重试；管理员可以「从站点撤回」，撤回后只有管理员能「重新推送」。
5. 删除中 / 删除部分失败的渠道冻结：不参与自动推送，不能编辑、启停、重试，只能重试删除。
6. 每次远程调用写一条推送日志（操作：创建 / 更新 / 删除 / 禁用并归档；触发方式：自动 / 手动重试 / 管理员撤回 / 用户删除），请求和响应摘要已脱敏；定时同步另写同步记录。

接口（下表按 `router/api-router.go` 实际路由整理；带「管理员」的接口对供应商返回 403，渠道、推送日志、概括接口对供应商只返回自己的数据）：

| 接口 | 说明 |
|---|---|
| `GET /api/status`、`GET /api/setup`、`GET /api/notice` | 公开：系统名称 / Logo 等前端状态、初始化状态（固定为已初始化）、公告 |
| `POST /api/user/login`、`POST /api/user/auth/refresh`、`POST /api/user/auth/logout` | 登录（用户名 + 密码）、用 refresh cookie 换新的 access token、登出 |
| `GET/PUT /api/user/self` | 个人资料（显示名称）、改密码（需要原密码；改密后其他会话全部失效，返回新的 access token） |
| `GET/POST/PUT /api/user/`、`GET /api/user/search`、`GET/DELETE /api/user/:id`、`POST /api/user/manage` | 用户管理（管理员）；`manage` 的 action：enable / disable / promote / demote / delete |
| `GET/PUT /api/option/` | 系统设置（管理员），只接受四个分区里的键 |
| `GET /api/site/`、`GET /api/site/:id`、`POST/PUT /api/site/`、`DELETE /api/site/:id` | 站点列表、详情（含可接收类型、规则、模板）、新建、修改（可接收类型、规则、分组：`channel_types` / `type_rules` / `type_groups`，每个类型必须有分组；`type_template_names` 给新建的模板命名）、删除（管理员） |
| `POST /api/site/test`、`POST /api/site/:id/test` | 测试连接（管理员）：带上凭据时测试凭据和管理员权限，不带时只测连通性；已有站点不带凭据时用已保存的凭据 |
| `POST /api/site/:id/sync`、`GET /api/site/:id/sync_logs` | 立即同步、同步记录（管理员） |
| `GET /api/site/templates`、`POST/PUT /api/site/:id/template` | 全部模板、新建（旧数据里缺模板的类型）/ 修改模板（管理员）：分组必填，`models` 为接收模型清单（只允许末尾 `*`）；保存后重新评估该站点的渠道。`DELETE /api/site/:id/template/:tid` 拒绝（模板随可接收类型存在） |
| `GET/POST/PUT /api/channel/`、`GET /api/channel/search`、`GET /api/channel/:id` | 渠道列表、新建（单个 / 批量 / 多 Key 聚合）、修改、搜索、详情；`models` 必填（空则 HTTP 400），表单之外的字段（分组、优先级等）即使提交也忽略；保存后自动推送 |
| `POST /api/channel/:id/status`、`POST /api/channel/status/batch`、`POST /api/channel/batch/tag` | 启停（同步到已推送站点）、批量启停、批量设标签 |
| `GET /api/channel/kd_meta` | 每个渠道的所属用户、推送状态（每站点一条，含合并后字段及来源）、删除状态、最近同步 |
| `GET /api/channel/push_preview?type=&base_url=&models=&channel_id=` | 编辑抽屉里的「将自动推送到」预览：每个站点将推送的模型（交集）、分组，或跳过原因 |
| `POST /api/channel/:id/push` | 重试推送；管理员带 `{"site_id": N}` 时对已撤回的站点「重新推送」 |
| `DELETE /api/channel/:id/push/:siteId` | 从站点撤回（管理员）：删除远程渠道（mangoglow 为禁用并归档） |
| `POST /api/channel/:id/kd_delete/start` → `POST .../kd_delete/site` → `POST .../kd_delete/finish` | 逐站点删除渠道；`DELETE /api/channel/:id` 和 `POST /api/channel/batch`（批量删除）走同样逻辑 |
| `GET /api/push_log/` | 推送日志（每次远程调用一条，已脱敏） |
| `GET /api/kd/overview`、`GET /api/kd/site_names` | 概括页数据、站点名称（供筛选） |
| `GET /api/channel/models`、`GET /api/channel/ops`、`GET /api/group/`、`GET /api/prefill_group`、`GET /api/user/2fa/status`、`GET /api/user/passkey`、`GET /api/authz/catalog` | 兼容 new-api 前端的只读接口：模型、分组取自调用者自己的渠道（管理员为全部渠道，并合并站点模板里的值）；2FA / Passkey 固定为未开启；权限目录为空 |

new-api 渠道页原有的测试渠道、查询余额、获取上游模型、复制渠道、多 Key 管理、标签模式等接口没有实现（返回 403），对应入口已从渠道行菜单和渠道表单（「从上游获取」）移除。

需要登录的接口都要在 `service/authz/policy.csv` 里有一行策略（角色、路径、方法），没有策略的接口对所有人返回 403。

## 扩展新的站点类型

站点适配层在 `service/siteadapter`，推送引擎只通过 `Adapter` 接口和远程站点打交道。

1. **加类型常量**：在 `constant/constant.go` 里加 `SiteTypeXxx`。
2. **实现 `siteadapter.Adapter`**：新建 `service/siteadapter/xxx.go`，实现 `Type`、`CanDelete`、`TestConnection`、`CreateChannel`、`UpdateChannel`、`DeleteChannel`、`EnableChannel`、`DisableChannel`、`GetChannel`、`ListChannels`。HTTP 请求用工厂传进来的 `*Client`，它已经处理了两种认证、会话缓存和自动重登、429 退避重试、调用记录和脱敏；远程错误统一返回 `*RemoteError`。不能真删除的站点让 `CanDelete()` 返回 `false`，`DeleteChannel` 返回 `DeleteOutcomeArchived`。
3. **注册**：在同一个文件的 `init()` 里注册工厂：

   ```go
   func init() {
       Register(constant.SiteTypeXxx, func(cfg Config, client *Client) (Adapter, error) {
           return &xxxAdapter{cfg: cfg, client: client}, nil
       })
   }
   ```

   类型专属配置放在站点的 `config` JSON 里，从 `cfg.Extra` 解析（参考 `mangoglow.go` 的 `security_gateway`）。
4. **写测试**：在 `service/siteadapter` 的测试里用共享假站点起一个 httptest 服务：

   ```go
   site, srv := newFakeSite(t, fakesite.VariantNewAPI) // 内部是 httptest.NewServer(fakesite.New(...))
   a := newTestAdapter(t, apiKeyConfig(constant.SiteTypeXxx, srv.URL), nil)
   res, err := a.CreateChannel(ctx, CreateRequest{Mode: ModeSingle, Channel: payload})
   require.NoError(t, err)
   assert.Equal(t, "sk-...", site.Channel(res.RemoteIDs[0])["key"])
   ```

   新站点的接口和已有两种差别较大时，在 `testutil/fakesite` 里加一个 `Variant`，测试和 `tools/fakesite` 会同时获得这种行为，不要另写一份假站点。`fakesite.Site` 提供 `RequestsTo`、`Channel`、`AddChannel`、`SetChannelFields`、`RateLimitNext`、`InvalidateSessions` 等方法用于断言和模拟远程变化。
5. **前端**：在站点表单的类型下拉里加上新类型（`web/src/features/sites/`），并同步 `docs/architecture.md`。

## CI

`.github/workflows/ci.yml`，在推送到 `main`、`thread/**` 和 Pull Request 时运行：

- **后端**：`gofmt -l`（有输出即失败）、`go vet ./...`、`go build ./...`、`go test ./...`（内嵌 PostgreSQL 二进制在 CI 里缓存）。
- 端到端测试（`e2e/`，Playwright）不在 CI 里，本地用 `make e2e` 跑。
- **前端**（`web/`）：`bun install --frozen-lockfile` → `bun run build`（先构建，会生成 `routeTree.gen.ts`）→ `bun run typecheck` → `bun run lint` → `bun run test`。lint 为阻塞：new-api 原有文件的已知问题在 `.oxlintrc.json` 里降为 warning，KeyDispatch 的代码和改动过的文件按 error 检查。

## 安全约定

- 任何真实密钥（站点凭据、渠道 Key、`sup_v1_` 等供应商密钥）都不能写进代码、文档、测试或提交；`.env` 已被 gitignore，`.env.example` 只有占位值。
- 站点凭据在数据库里加密存储，界面只显示掩码；推送日志里的请求和响应摘要已脱敏。
- 密码用 bcrypt 存储，任何接口都不返回密码哈希；登录失败按用户名和 IP 限流。
