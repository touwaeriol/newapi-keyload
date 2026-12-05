# mangoglow.org 真实联调记录（t20）

日期：2026-12-05。平台跑在本机，用的是独立的临时实例：端口 37312，`SYNC_ENABLED=false`，临时库 `keyload_live`。联调结束后已经停掉实例、删除这个库，日志里没有密钥。本文不含任何密钥。

## 范围和结论

- 用户没有提供真实的 `sup_v1_` 供应商密钥，答复是「随便密钥测试就行了」。所以这次用一把明显是假的密钥（形如 `sup_v1_keyload-test-dummy-…`）对真实站点 `https://mangoglow.org` 联调，`New-Api-User` 是 160。
- 验证了：
  - 真实站点的鉴权失败路径，从测试连接到推送、重试、撤回都走了一遍；
  - 创建请求的格式符合站点要求；
  - 推送日志和服务日志都已打码。
- **没有**在站点上建出任何渠道：所有写请求都被站点以 401 拒绝，所以没有远程渠道 ID，也没有需要禁用或归档的测试渠道。
- 「推送（创建）→ 更新 → 撤回（禁用 + 归档）」的成功路径需要真实密钥才能验证，这次没有做。之前 t2 用真实密钥做过兼容性验证（见 mangoglow 兼容性报告 v3）：创建、批次轮询、`lifecycle` 的禁用和归档都可用，普通 `PUT /api/channel/` 返回 `Invalid parameters`。

## 步骤和响应

| # | 操作（平台界面 / 接口） | 远程请求 | 远程响应 | 平台表现 |
|---|---|---|---|---|
| 1 | 站点管理 → 新增站点：类型 mangoglow，地址 `https://mangoglow.org`，认证方式「API Key + 用户 ID」，用户 ID 160 → 测试连接 | `GET /api/channel/?id_sort=true&p=1&page_size=1` | HTTP 401 `SUPPLIER_API_KEY_INVALID` | 抽屉显示「连接失败：远程站点返回错误（HTTP 401 SUPPLIER_API_KEY_INVALID）：supplier API key is invalid」 |
| 2 | 创建站点，可接收类型选 OpenAI，规则用 `base_url == null` | — | — | 保存成功 |
| 3 | 新建渠道 `keyload-test-1`：tag `keyload-test`，类型 OpenAI（1），key `sk-keyload-test-0001`，base_url 留空，group `openai`，模型 `gpt-3.5-turbo` → 自动推送 | `POST /api/channel/`（单个模式，带 `request_id` 和 `security_gateway`） | HTTP 401 `SUPPLIER_API_KEY_INVALID` | 推送记录「失败」，原因写明远程错误；没有远程渠道 ID |
| 4 | 手动重试（`POST /api/channel/1/push`） | `POST /api/channel/` | HTTP 401 | 推送日志新增一条，触发方式「手动重试」，结果失败 |
| 5 | 管理员从站点撤回（`DELETE /api/channel/1/push/1`） | 无（没有远程渠道，不需要调用远程） | — | 成功，渠道对该站点标记为已撤回 |

步骤 3 推送日志里记录的请求（原样摘录，已打码）：

```
POST /api/channel/
Authorization: Bearer sup_****0000
New-Api-User: 160

{"channel":{"base_url":"","group":"openai","key":"sk-k****0001","models":"gpt-3.5-turbo","name":"keyload-test-1","status":1,"tag":"keyload-test","type":1,...},
 "mode":"single","request_id":"<uuid>",
 "security_gateway":{"mode":"random","proxy_address":"","request_region":"intl","request_type":"distill","static":false,"timeline":"SHORT"}}
```

## 打码检查

- 推送日志：`Authorization` 只显示 `sup_****` 加末 4 位，渠道 key 只显示 `sk-k****0001`。在推送日志接口的完整返回里搜索完整密钥，0 处命中。
- 服务日志（`live.log`）：搜索完整密钥，0 处命中，也没有 error 或 panic。
- 联调中发现并修复了一个打码问题：账号密码认证登录时，推送日志里的 `password` 字段原来用的是 Key 的打码方式，会露出首尾各 4 位。现在改为完全打码 `********`。站点详情里的密码掩码也一起改了。

## 遇到的问题

- 测试连接失败时，站点仍然可以保存。这是设计上的取舍：测试连接是可选步骤。保存后站点会显示连接失败，渠道推送会失败并写明原因。
- 用真实密钥复测时，需要重点看两项：
  - 普通 `PUT /api/channel/` 返回 `Invalid parameters`：编辑同步时，推送记录会变成「失败」，原因写明远程报的错；敏感字段走 `sensitive-config`。
  - 撤回或删除时 `lifecycle` 的禁用和归档在真实站点上的表现。

## 用真实密钥复测的方法

1. 起一个独立实例，用临时库，关掉定时同步：`SYNC_ENABLED=false`。
2. 在站点抽屉里填密钥，用户 ID 填 160，点测试连接，应该显示「…API Key 有管理员权限…」。
3. 按上表第 2–5 步操作，最多建 2 个渠道，名称和 tag 都带 `keyload-test`，用假的渠道 key。
4. 结束时在站点详情的「已推送渠道」里，或用 `GET /api/channel/:id`，确认测试渠道 status=4（已归档）。记下远程渠道 ID，删掉临时库。
