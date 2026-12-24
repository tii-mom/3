# A9 代币支付与钱包登录接入说明

本文记录 3API 对桌面 A9 项目的复用边界、本机实现和上线前仍需完成的事项。本文与代码仅完成本机开发/验证，没有推送、部署、修改生产数据库或发起真实链上支付。

## 1. 对 A9 项目的复用调研

| A9 项目实现 | 在 3API 的处理 |
|---|---|
| `backend/src/ton-address.mjs` 的 TON 地址解析、CRC16 与规范化 | 移植为 Go `internal/a9/address.go`，兼容 raw 与 friendly 地址 |
| `backend/src/auth.mjs` 的 `ton_proof` 校验、StateInit / 钱包代码哈希白名单、Ed25519 签名和消息编码 | 移植为 Go `internal/a9/proof.go`；使用 `tonutils-go` 解析 StateInit/BoC |
| `packages/pulse/transactions/client.js` 与 `wallet.js` 的登录交互 | 在 3API Vue 前端用 `@tonconnect/ui` + `@ton/core` 重新实现，签发 3API 自己的 JWT 会话 |
| `backend/src/toncenter.mjs` 的 Jetton transfer 查询、`_verifiedPaymentHead`、`isFinalizedWalletTransaction`、`_verifyA9Delivery`、InternalTransfer/forward payload 解码 | 移植为 Go `internal/a9/strict.go` + `toncenter.go`：head 交叉核对、JettonWallet 固定地址、发送/接收交易 finality、内部消息链、body hash 与 memo 校验；通过 TonCenter v3 HTTP API 查询交易、v2 查询 get-method/head |
| `backend/src/vendor/v15-constants.js` 的 TEP-74 参数 | 复用 0.12 TON 附加费、`forward_ton_amount=1` 和 standard AskToTransfer body 布局，在 Go 端生成交易 payload |
| A9 的 Cloudflare Worker/D1 会话、Telegram 绑定、商品、订单、返利、金库 | **不复用**。3API 有自己的用户、JWT、商城订单和结算账本，A9 的 D1 数据与 3API 不共享 |

限制：钱包登录支持 A9 白名单中的 `v3r1 / v3r2 / v4r2 / v5beta / v5r1` 标准钱包；A9 的 WalletTg 链上活跃校验暂未移植，会以 `A9_PROOF_INVALID` 拒绝。仅启用 TON 主网。

## 2. 已实现能力

- **A9 钱包登录**：登录页新增“连接 TON 钱包登录”。服务端签发一次性挑战和 HttpOnly 尝试 Cookie；客户端通过 TON Connect 返回 `ton_proof`；服务端校验后签发 3API 原有 Token Pair。
- **独立钱包账号**：首次成功登录会创建独立的 3API 用户并写入 `a9_wallet_bindings`；一个钱包只对应一个 3API 用户，一个用户只绑定一个钱包。已有邮箱用户可在商城下单弹窗内绑定钱包。
- **商城 A9 定价**：商品列表返回 `price_a9_raw`（9 位小数原子单位）、`price_a9_source`、`price_a9_available`；后台商品可设置 `price_a9_override_raw` 作为单品专属 A9 价。
- **统一汇率**：后台“商城管理 → A9 代币支付设置”可修改 `1 A9 = ? CNY`、取整增量和开关。默认值：**1 A9 = ¥0.10，向上取整到 0.01 A9**。
- **A9 下单**：登录态 `/shop` 选择 A9 后创建独立的 `a9_payments` 支付单；30 分钟支付窗口，链上备注为 `3API:A9:<商城订单号>`，`query_id` 等于支付单 ID。
- **支付准备**：服务端查询付款钱包的 A9 JettonWallet，返回 TON Connect 可直接签名的单条交易；附加 0.12 TON，`forward_ton_amount=1`，备注在 forward payload。
- **链上严格核验**：服务端只信 TonCenter 链上数据，不接受客户端提交的 tx hash。不是只看 v3 `/jetton/transfers` 索引行，而是重新证明：
  - v2 `getMasterchainInfo` 与 v3 `masterchainInfo` 均为 `workchain=-1`，v3 `global_id=-239`，取两个 head 的较小 seqno 作为最终性上界；同 seqno 时两者 root hash 必须一致。
  - 用 A9 Jetton master 的 `get_wallet_address` get-method 重新计算并固定付款方/收款方的 JettonWallet，校验与候选转账的 `source_wallet`/`destination_wallet` 一致。
  - 通过 v3 `/transactions?account=<发送方JettonWallet>&hash=<sender_tx>` 取得唯一发送交易，要求 finalized、非 emulated、非 aborted/bounced、compute/action 阶段成功、退出码 0、`mc_block_seqno>0` 且不超过已验证 head，并核对候选人 `trace_id`、`lt`、`now`。
  - 在发送交易 `out_msgs` 中要求唯一一条从发送方 JettonWallet 到收款方 JettonWallet 的 InternalTransfer，完整解析 BoC body：opcode `0x178d4519`、`query_id`、金额、发起人 owner，以及 out_msg 与 `message_content.hash` 的 body hash。消息按 `msg_hash` 再查 v3 `/transactionsByMessage` 得到唯一收款交易，校验账户、in_msg hash、body hash 与发送消息一致、块号/逻辑时间顺序正确且同样 finalized。
  - 从收款 InternalTransfer body 的 `forward_payload` 解码文本备注（兼容 inline/ref Either），必须精确等于本单 `3API:A9:<商城订单号>`；三笔 hash（发送交易、收款交易、消息）必须互异，三个 `trace_id` 必须一致。
- **结算证据与交付**：只有上述严格证明全部通过，才在同一事务写入 `verification_version=2`、发送/收款交易哈希、消息哈希、trace_id、masterchain 块号并标记 `paid`，随后调用商城交付。任何证据未就绪时保持 `pending` 等待重试，RPC 错误按不可用 fail-closed，去除该候选；矛盾/失败证据进入 `review` 不自动发货。后台协程每 15 秒重试待支付/过期宽限期内的支付单。
- **异常支付**：错金额或超过支付窗口的转账进入 `review`，不自动发货；24 小时宽限期后仍未结算的过期 A9 订单关闭商城订单；未支付订单可重新选其它方式下单（A9 订单不能与 CNY 返点余额混合抵扣）。
- **后台可见**：商城订单接口会附带 `a9_payment` 状态、金额、付款地址、备注和交易哈希。后台订单列表显示 A9 支付信息。

## 3. 配置

以下均为后端环境变量：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `A9_NETWORK` | `mainnet` | 只支持 `mainnet` |
| `A9_MERCHANT_WALLET` | 本次提供的 `UQB_81MF…9tRu` | 独立收款钱包；规范化后为 `EQB_81MF…omr` |
| `A9_DAPP_ORIGIN` | `https://3api.shop` | TON Connect manifest 的 `url` 与 `ton_proof` 允许域名；本机预览设为 `http://localhost:13000` |
| `A9_TONCENTER_API_URL` | `https://toncenter.com/api/v3` | TonCenter v3 基础地址 |
| `A9_TONCENTER_V2_API_URL` | `https://toncenter.com/api/v2` | TonCenter v2 基础地址，用于主链头与 `get_wallet_address` get-method |
| `A9_TONCENTER_API_KEY` | 空（回退 `TONCENTER_API_KEY`） | **生产必须配置**，否则公共限流会返回 429，核验接口会 fail-closed 返回 503 |
| `A9_PAYMENT_ENABLED` | `true` | 环境级硬开关 |
| `A9_PAYMENT_TTL_MINUTES` | `30` | 支付窗口（5–1440 分钟） |

主网 A9 Jetton master 固定为 `EQD5ERoni3ivh1NENIOFB7LqvkCZxCukHEnMxDJQvGabgDmT`（本次已只读核对链上 `active`、`mintable=false`、9 位小数）；可用 `A9_JETTON_MASTER_ADDRESS` 覆盖。

`deploy/docker-compose.local.yml`、`docker-compose.yml`、`docker-compose.standalone.yml` 的 `sub2api.environment` 已写入上述 A9 变量透传，`deploy/.env.example` 与 `.env.production.example` 增加了无密钥占位项。只把 Key 写进 `.env` 不够，必须同时有 compose 透传。

运行数据库迁移 `backend/migrations/217_a9_wallet_token_payment.sql` 和 `218_a9_strict_finality_evidence.sql`。迁移幂等，只新增列/表，不回填或改写历史订单；218 为严格证明增加 `verification_version`、`recipient_tx_hash`、`message_hash`、`trace_id`、`mc_block_seqno` 和唯一索引。历史已付款订单保留 `verification_version=0`，不会被伪标为已通过严格核验。

## 4. API 摘要

- `GET /api/v1/a9/config`
- `GET /api/v1/a9/tonconnect-manifest`
- `POST /api/v1/auth/a9/challenge`（写一次性尝试 Cookie）
- `POST /api/v1/auth/a9/verify`
- `GET /api/v1/auth/a9/wallet`（需登录）
- `POST /api/v1/auth/a9/bind/challenge` / `bind/verify`（需登录）
- `GET|PUT /api/v1/admin/shop/a9-settings`
- `GET /api/v1/shop/a9-payments/:id`
- `POST /api/v1/shop/a9-payments/:id/prepare`
- `POST /api/v1/shop/a9-payments/:id/verify`

## 5. 验证结果（2026-12-24，本机隔离环境）

- Go：`go build ./...`；`go test ./internal/a9 ./internal/service`；`go test ./internal/handler/... ./internal/server/routes ./cmd/server`；`go vet ./internal/a9`；`go mod verify` 全部通过。
- A9 验签测试使用 A9 仓库公开的 4 条真实 `ton_proof` 钱包向量（v4r2 主网/测试网、v5r1 测试网、v3r1 主网），并覆盖篡改签名、StateInit、公钥、域名、网络、载荷与超时的拒绝路径。
- TEP-74 payload 单测重新解析 BoC，核对 opcode、query_id、金额、目标地址、回响地址、forward amount 与文本备注；附加金额与 A9 的 P2P 转账常量一致。
- **严格 finality 核验测试**：使用一笔真实 A9 主网 finalized 转账捕获的公开数据（转账索引行、发送交易、收款交易、v2 `get_wallet_address` 返回）构造离线 httptest 服务，完整通过严格证明；并覆盖发送交易 aborted/pending、交易块超出已验证 head、发送交易未索引、RPC 503、收款账户不匹配、候选 trace 不一致等拒绝/待处理分支。另用临时手工探针（不纳入 CI）以已保存的 TonCenter Key 对该真实主网记录完成一次只读严格核验，返回发送/收款/消息 hash 与 masterchain 块；没有发起真实支付。
- 前端：`pnpm run build`（含品牌、typecheck、Vite、SEO 检查）；`pnpm exec vitest run` 196 文件 / 1330 用例通过；改动文件 ESLint 通过；`pnpm audit --prod` 的 3 个 high 均来自原有 `@lobehub/icons`/`axios` 传递依赖，本次新增包不在其中。
- 独立 Docker Postgres/Redis + 真实后端 + Vite dev 全栈：隔离库验证了 217 迁移（含重复执行）、管理员后台修改汇率后 A9 价格重算、单品专属价不受汇率变化影响、`/auth/a9/wallet` 钱包绑定状态、`/shop` A9 下单与独立 `a9_payments` 记录，以及无余额钱包 prepare 返回 409 的可理解错误。本地验收的测试钱包绑定是直接写入隔离测试库的，未声称完成真实钱包交互式绑定。
- 全新隔离数据库验证后端自动初始化成功应用 217/218，218 证据列与 `a9_payment_settings` 默认值存在；三个 compose 文件用 `docker compose config` 验证均会把 A9 变量传入 `sub2api` 容器。
- 本地全栈使用假验收商品、测试绑定钱包和本地管理员；没有使用真实资金完成链上支付。

预览截图保存在工作区 `/Users/yu1/Desktop/3api/a9-preview/`，不在本源码仓库内。

## 6. 上线前仍必须完成

1. 推送/部署前按项目发布规范备份生产库、在隔离环境复核 217/218 迁移；本次没有执行提交、推送或部署。
2. 把已在 Mac 受限文件保存的 Key 注入服务器 `/opt/sub2api-deploy/.env` 的 `A9_TONCENTER_API_KEY`（不要写进 Git/聊天/文档），确认部署 compose 含有本仓库新增透传，确认 `/api/v1/a9/tonconnect-manifest` 从公网 HTTPS 可达且 `A9_DAPP_ORIGIN` 与正式站点 origin 完全一致。
3. 用**独立的小额真实主网钱包**完成一次真实登录和最小金额 A9 支付联验，并验证订单、交付、后台状态与最终上链；本次没有也不能以测试向量替代这一步。
4. 本次严格证明移植了 A9 `_verifyA9Delivery` 的交易级校验，但仍以 TonCenter 为可信数据源，不是自建 TON liteserver/轻客户端独立共识证明。A9 源码中的 `matchesTonChainIdentity` 还核对 `result.init.root_hash` 链创世身份和持久化扫描游标；公开 TonCenter v2 `getMasterchainInfo` 实际返回 `result.last` 而非 `result.init`，因此 3API 用 v2/v3 双 head、v3 `global_id=-239`、最小 seqno 和同高度 root hash 核对作为网络/最终性上界，没有照搬 A9 Worker 的创世身份/检查点。若要对超大额真实资金进一步降信任，应增加 TON liteserver 独立核验或采用 A9 官方核验回执。
5. A9 订单不产生 CNY 返点佣金（无法用人民币返点抵扣 A9）。退款与错付只能人工对账处理，尚无自动退 A9 流程；如需自动化需另行设计退款钱包、储备与授权。
6. A9 支付单的付款方必须是与 3API 账号绑定的钱包；如遗失钱包或需更换绑定，目前没有自助解绑/改绑流程。
7. 现有运营缺口仍需补：`review` 后台处理/自动退款、库存预占、TonCenter 配额/告警/备用节点、钱包解绑、显式重放/故障演练（本次已做交易级重放拒绝，但未做生产级全链路演练）。
