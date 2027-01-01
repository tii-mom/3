# A9 代币支付与钱包登录接入说明

## 充值和订阅开放范围

本版本默认禁止新增 A9 余额充值和订阅订单。原商城的商品支付和 TON 登录继续使用各自的既有条件。公开接口的 `payment_enabled` 不能表示某个账号有权使用充值和订阅。

- `A9_UNIFIED_CHECKOUT_ENABLED` 只有小写 `true` 生效。正式备用实例始终强制为 `false`。
- **全部登录账号**需要 `A9_UNIFIED_CHECKOUT_ALL_USERS=true`，同时 `A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS` 必须未设置或严格为空。名单中含任何字符（包括空格）时，所有账号均无法新开 A9 充值和订阅。全用户开关只接受小写 `true`、小写 `false` 或空值，其他值一律关闭新增入口。
- **指定账号**使用 `A9_UNIFIED_CHECKOUT_ALL_USERS=false` 或不设置该项、留空。`A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS` 接受以英文逗号隔开的 1 至 100 个不重复的 3API 用户编号。每项只能包含十进制正整数，最大为 9223372036854775807，首尾允许普通空格。空名单、空项、前导零、加号、换行、通配符、邮箱和钱包地址都会使整份名单失效。不要把实际编号提交到仓库、流水线日志或前端。
- 两种模式都需要开启总开关，以服务端认证的正数用户编号为准。充值和订阅共用开放范围，支付配置、钱包绑定、套餐资格和限额等规则仍然生效。获准但未绑钱包的账号可见绑定入口，不能发起支付。
- 进程启动时读取设置。变更或撤销后须确认全部可签发实例已换用同一配置、旧实例已退出。退出后旧的已签名请求仍可能到达链上。暂停新签发时保留订单查询、对账和唯一交付，不能清空订单或强行重试。刷新页面会重新请求个人选项，旧页面仍由服务器最终拒绝越权操作。

### 上线核对

1. 先确认当前抽查版本、批准窗口、容量、增量保护、最新可恢复备份和兼容备用。切换前排空旧写入和签发路径，避免同一笔请求由网关重试。旧程序不能在新结构上直接回滚。
2. 首次升级时总开关和全用户开关都保持关闭，名单为空。核对 219 至 221、登录、原支付渠道、原商城、队列及财务差异。部署本身不代表允许开放。全程避免多套签发策略并行。
3. 按批准范围配置主实例。交替核对已绑钱包、未绑钱包和未登录会话的 `/api/v1/payment/checkout-info`。未登录请求必须被拒绝，个人响应不得共享缓存。指定账号模式还须核实名单外不显示 A9，直接请求充值、订阅或准备钱包支付均被拒绝。使用合成数据演练写入路径。正式站不发测试交易。
4. 发现异常立即暂停新签发。跨实例撤销时先隔离仍有旧权限的实例。继续核对在途交易。收款证据须匹配收款方、合约、付款人、金额、备注与订单，重复确认最多交付一次。未获授权不得查询正式订单或要求试付。

## 接入范围

> - **官网首页**：商品卡显示 A9 定价；下单抽屉显示“A9 代币（TON）支付”入口。登录用户点击后带当前商品进入 `/shop?product=<id>&method=a9&buy=1` 并自动打开已选 A9 的确认抽屉；访客先跳转登录并保留目标地址。连接/绑定 TON 钱包仍在下单确认和应用内完成。
> - **登录商城 `/shop`**：保留原有 A9 购买全流程。
> - **充值 / 订阅页 `/purchase`（余额充值 + 订阅套餐）**：`/payment/checkout-info` 在账号获准且 A9 已配置并启用时附带 `a9` 配置并把 `a9` 加入可见支付方式。充值金额与订阅套餐以人民币口径折算 A9（订阅沿用可选 USD→CNY 汇率，A9 不收法币通道手续费），A9 数量由后端按后台 `1 A9 = ? CNY` 定价锚与取整增量权威计算；前端仅有等价的展示换算。
> - A9 属于**登录账号 + 已绑定 TON 钱包**的支付方式；页面未绑定钱包时只显示“连接并绑定 TON 钱包”，不会创建发票。访客在首页只能看到入口，需先登录。
> - **我的订单**：统一支付订单列表显示“A9 代币（TON）”和“继续 A9 支付”；A9 待支付单不提供取消按钮（接口也会拒绝取消），可从订单继续打开 A9 签名对话框。`GET /api/v1/payment/orders/:id/a9-payment` 返回归属当前用户的发票。
> - **后台统一订单**：A9 支付单与其他支付单一同进入 `payment_orders`/订单管理，支付方式筛选项与列表标签已支持 `a9`。

## 2026-12-25 全站统一 A9 支付实现

### 数据与状态机

- 新迁移 `backend/migrations/219_a9_universal_payment_invoices.sql`：`a9_payments.shop_order_id` 改为可空；新增 `payment_order_id`（唯一、指向 `payment_orders`）与 `order_type`（`shop` / `balance` / `subscription`）。CHECK 约束保证商城发票只挂商城订单、充值和订阅发票只挂统一支付订单；历史行全部自动保持 `shop` 且满足约束。验证记录见本文件第 7 节。
- 统一支付订单（余额充值、订阅）在 `payment_orders` 中 `payment_type='a9'`，`a9_payments.payment_order_id` 关联发票；`pay_amount` 存人民币参考应付额，实际扣付 A9 数量以 `a9_payments.amount_a9_raw` 为准。`payment_orders` 的既有余额/订阅交付、状态、幂等逻辑原样复用。
- `CompleteA9Payment` 只在发票满足 `status='paid'`、`verification_version>=2`、金额>0、`tx_hash` 与参数一致且关联订单/类型一致时，才把 `payment_orders` 从 `PENDING`/`EXPIRED` 原子更新为 `PAID`，并调用既有 `executeFulfillment`；同时写 `ORDER_PAID`（过期恢复另有 `ORDER_RECOVERED`）审计与 `provider_snapshot` A9 证据。交付失败时订单已 `PAID`，A9 后台协程会在 15 秒冷却后重试补齐，不会二次扣款。
- 后台仍复用同一个严格 finality 核验和 24 小时宽限窗口；过期后迟到的已验证 A9 转账仍可恢复为已支付，但统一订单到期前不可由用户/管理员取消（`A9_PAYMENT_NOT_CANCELLABLE`）。到期任务可将其标为 `EXPIRED`，A9 发票在宽限期内仍可由核验恢复。
- `GET /api/v1/payment/checkout-info` 新增 `a9` 配置块；`POST /api/v1/payment/orders` 支持 `payment_type=a9` 且仅允许 `order_type=balance|subscription`（商城继续走 `/shop` 及 `ShopView`）。既有 `/api/v1/shop/a9-payments/:id/{prepare,verify}` 可服务统一发票；新增 `GET /api/v1/payment/orders/:id/a9-payment` 用于恢复待支付发票。
- A9 支付单不产生 CNY 返点、不能用人民币返点抵扣；A9 退款仍为人工对账，未新增自动退 A9 流程。

### 2026-12-25 本机验证（隔离 Docker Postgres/Redis，无真实资金）

- 全新库实际应用 217、218、**219** 迁移；`\d a9_payments` 确认 `shop_order_id` 可空、`payment_order_id`/`order_type` 存在，两个 CHECK 约束存在，错误目标形态插入被 `a9_payments_target_shape` 拒绝。
- 隔离库（管理员账号临时绑定测试钱包）通过真实 HTTP 调用：`checkout-info` 返回 `a9.enabled=true`、`a9` 方法与订阅套餐；`POST /payment/orders` 创建余额充值单 100 元 -> 发票 `100.000000000 A9`（raw `1,000,000,000,000`）和订阅单 399 元 -> 发票 `3,990 A9`（raw `3,990,000,000,000`），`order_type`/`payment_order_id`/memo 正确。
- 在隔离库把两张发票设为严格证明已通过状态后经正常 `/shop/a9-payments/:id/verify` 触发补齐：两张 `payment_orders` 状态 `COMPLETED`，余额从 0 增至 `100.00000000`，`user_subscriptions` 新增 1 条 30 天订阅；重复 verify 后余额仍为 100、订阅仍为 1，审计含 `ORDER_PAID`/`RECHARGE_SUCCESS`/`SUBSCRIPTION_ASSIGNED`/`SUBSCRIPTION_SUCCESS`。本地 429 仅由重复浏览器测试遗留待支付单触发既有 `TOO_MANY_PENDING`，清理测试待支付单后通过；这是本地测试数据卫生，不是代码缺陷。
- A9 待支付统一订单取消接口返回 400 `A9 on-chain payments cannot be cancelled; wait for expiry`。
- 构建产物 + 本地后端 + 无头 Chromium（1440 桌面与 390 手机，无真实签名/资金）：充值页显示 A9 方式、绑定钱包和 A9 金额，点击“确认支付 100 A9”打开“余额充值单”A9 对话框；订阅页套餐标价 `3,990 A9`，确认打开“订阅单”对话框；关闭后“稍后支付”卡片保留；“我的订单”出现“继续 A9 支付”并可重新打开发票；首页商品卡显示 `1,200 A9`，下单抽屉显示 A9 入口，登录用户点击进入已预选 A9 的商城下单抽屉，访客点击跳转 `/login?redirect=/shop?...`（手机 390 无横向溢出）。截图与机器记录保存在工作区 `a9-universal-payments-preview/`。
- 自动化：前端全量 Vitest（含新增 A9 换算/OrderSheet 测试）、ESLint、typecheck、Vite 构建与 SEO 检查通过；后端 `internal/service`、`internal/handler`、`internal/payment/...` 测试与编译通过。**未进行真实 TON 签名/真实 A9 支付，未合并、未部署生产。**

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
- **USDT 参考价** 在「商城管理 → A9 代币支付设置」填写 1 A9 对应的 USDT 单价。留空保存后不展示。商品按应付的 A9 数量折算，含向上取整和单品专属价。读取失败时仅显示 A9。设置独立存储在 settings 的 `shop_a9_usdt_per_a9` 项中，无需迁移，不参与定价、下单、到账或历史订单核算。
- **实际计费** 在「支付开关与计费设置」中管理原有开关、计费基准与取整增量。默认每枚 A9 对应 ¥0.10，向上取整到 0.01 A9。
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

运行数据库迁移 `backend/migrations/217_a9_wallet_token_payment.sql`、`218_a9_strict_finality_evidence.sql` 与 **219_a9_universal_payment_invoices.sql**（2026-12-25 新增；尚未上生产）。迁移幂等，只新增列/表/约束，不回填或改写历史订单；218 为严格证明增加 `verification_version`、`recipient_tx_hash`、`message_hash`、`trace_id`、`mc_block_seqno` 和唯一索引；219 将发票目标扩展到统一余额/订阅支付单。历史已付款订单保留 `verification_version=0`，不会被伪标为已通过严格核验。

## 4. API 摘要

- `GET /api/v1/a9/config`
- `GET /api/v1/a9/tonconnect-manifest`
- `POST /api/v1/auth/a9/challenge`（写一次性尝试 Cookie）
- `POST /api/v1/auth/a9/verify`
- `GET /api/v1/auth/a9/wallet`（需登录）
- `POST /api/v1/auth/a9/bind/challenge` / `bind/verify`（需登录）
- `GET /api/v1/public/shop/a9-usdt-reference` 返回 `usdt_per_a9` 字符串。未设置时返回空串。
- `PUT /api/v1/admin/shop/a9-usdt-reference` 仅允许管理员保存 `usdt_per_a9`，传入正十进制字符串（最多 7 位整数和 12 位小数）或空字符串。
- `GET|PUT /api/v1/admin/shop/a9-settings`
- `GET /api/v1/shop/a9-payments/:id`
- `POST /api/v1/shop/a9-payments/:id/prepare`
- `POST /api/v1/shop/a9-payments/:id/verify`
- `GET /api/v1/payment/orders/:id/a9-payment`（2026-12-25 新增，恢复当前用户统一订单的 A9 发票）
- `POST /api/v1/payment/orders` 支持 `payment_type=a9`（仅 `balance`/`subscription`，2026-12-25 新增）
- `GET /api/v1/payment/checkout-info` 的 `a9` 配置块与 `a9` 方法（2026-12-25 新增）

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

## 6. 2026-12-24 基线验收与当时上线前事项（历史记录）

1. 推送/部署前按项目发布规范备份生产库、在隔离环境复核 217/218 迁移；本次没有执行提交、推送或部署。
2. 把已在 Mac 受限文件保存的 Key 注入服务器 `/opt/sub2api-deploy/.env` 的 `A9_TONCENTER_API_KEY`（不要写进 Git/聊天/文档），确认部署 compose 含有本仓库新增透传，确认 `/api/v1/a9/tonconnect-manifest` 从公网 HTTPS 可达且 `A9_DAPP_ORIGIN` 与正式站点 origin 完全一致。
3. 用**独立的小额真实主网钱包**完成一次真实登录和最小金额 A9 支付联验，并验证订单、交付、后台状态与最终上链；本次没有也不能以测试向量替代这一步。
4. 本次严格证明移植了 A9 `_verifyA9Delivery` 的交易级校验，但仍以 TonCenter 为可信数据源，不是自建 TON liteserver/轻客户端独立共识证明。A9 源码中的 `matchesTonChainIdentity` 还核对 `result.init.root_hash` 链创世身份和持久化扫描游标；公开 TonCenter v2 `getMasterchainInfo` 实际返回 `result.last` 而非 `result.init`，因此 3API 用 v2/v3 双 head、v3 `global_id=-239`、最小 seqno 和同高度 root hash 核对作为网络/最终性上界，没有照搬 A9 Worker 的创世身份/检查点。若要对超大额真实资金进一步降信任，应增加 TON liteserver 独立核验或采用 A9 官方核验回执。
5. A9 订单不产生 CNY 返点佣金（无法用人民币返点抵扣 A9）。退款与错付只能人工对账处理，尚无自动退 A9 流程；如需自动化需另行设计退款钱包、储备与授权。
6. A9 支付单的付款方必须是与 3API 账号绑定的钱包；如遗失钱包或需更换绑定，目前没有自助解绑/改绑流程。
7. 现有运营缺口仍需补：`review` 后台处理/自动退款、库存预占、TonCenter 配额/告警/备用节点、钱包解绑、显式重放/故障演练（本次已做交易级重放拒绝，但未做生产级全链路演练）。
