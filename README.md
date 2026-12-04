# KeyDispatch · 上 key 渠道分发平台

供应商把渠道（上游 Key）维护到本平台，平台按管理员配置的站点规则自动推送到远程 new-api 类站点，并定时回拉远程渠道状态和已用额度。

> 正在开发中，本 README 会在联调阶段补全。架构和数据模型见 [docs/architecture.md](docs/architecture.md)。

## 快速开始（Docker Compose）

```bash
cp .env.example .env   # 修改其中的数据库 / Redis 密码、SESSION_SECRET、CRYPTO_SECRET、INITIAL_ADMIN_PASSWORD
docker compose up -d --build
```

默认监听 `http://localhost:3000`。首次启动时用 `.env` 里的 `INITIAL_ADMIN_USERNAME` / `INITIAL_ADMIN_PASSWORD` 创建第一个管理员（已有管理员时忽略），供应商账号由管理员在「用户管理」里创建，没有自助注册。经 HTTPS 访问时把 `SESSION_COOKIE_SECURE` 设为 `true`。

## 本地开发

依赖：Go 1.25+、Bun 1.4+、PostgreSQL、Redis（可选）。

```bash
make web          # 构建前端
make backend      # 构建后端（embed 前端）
SQL_DSN=postgres://... SESSION_SECRET=... CRYPTO_SECRET=... ./keydispatch

make test         # 后端测试（自动启动内嵌 PostgreSQL）
make lint         # gofmt + go vet + 前端 lint
```

前端开发：`cd web && bun run dev`（`/api` 代理到 `http://localhost:3000`）。

## 安全

任何真实密钥（站点凭据、渠道 Key）都不能写进代码、文档或提交；`.env` 已被 gitignore。站点凭据在数据库里加密存储。

本仓库为私有仓库，不附带开源许可证。
