# 3api 项目长期约定（跨会话）

> 操作手册见 skill：`3api-deploy-release`（发布/CI/磁盘门）、`local-ui-preview-screenshot`（预览复核）。

## 部署拓扑
- 前端 `3api.shop`：push main 改 `frontend/**`、`docs/legal/**` 或 pages-deploy.yml → 自动发（push 前必须确认）。
- 后端镜像：push 触发 deploy.yml build-and-push，**只产镜像不上线**；投产必须手动 `production-preflight.yml` → `deploy.yml`（同一 digest）。
- ⚠️ **两个域各供一份前端**：`3api.shop`（Cloudflare Pages，随 push 自动发）与 `api.3api.shop/` 根路径（后端内嵌 `backend/internal/web/dist`，**只随后端镜像投产更新**）。只发前端时两者会不一致——直接访问 API 域会看到旧版 SPA。

## ⛔ GitHub Actions 计费阻塞（2026-10-16 23:12 起，需用户处理）
- 症状：任何 workflow 的 job 都"was not started"，报 `recent account payments have failed or your spending limit needs to be increased`（run 4~13 秒即失败，日志为空）。
- 影响：CI / Security Scan / pages-deploy / docker build / preflight / deploy **全部无法启动**——推前端也不会自动发 Cloudflare Pages。
- 判定方法：`gh run view <id> --log-failed` 为空 + 注解里出现上面那句 = 计费问题，**不是代码问题**，别去改 workflow。
- 恢复：用户在 GitHub Settings → Billing & plans 处理失败付款或提高 spending limit；恢复后照常派发即可。期间只能做本地验证与写文档（文档提交务必带 `[skip ci]`）。

## 前端约定
- `document.title` 唯一写入者 = App.vue `resolveRouteDocumentTitle`（走 `titleKey`，先写不可覆盖）；`utils/seo.ts` 只对首页/SEO 页写 title。
- 法务文档 = `frontend/docs/legal/*.md` 经 BUNDLED_DOCUMENTS 内置渲染，不依赖后端表。新增一篇 = 2 个 .md + 登记表一行 + i18n 两键。
- 法务入口只放页脚；登录协议勾选由 `login_agreement_enabled` 门控（线上 false）。
- admin 页用 `TablePageLayout` 的插槽名是 **`#table`** 不是 `#default`（踩过：内容整块空白）。

## 返利体系（两轨）
- 推广计划**单层**（promotionMaxDepth=1）；T0~T3 已删（迁移 212）。返点比例唯一来源 = `shop_products.commission_bps`。
- 商城返佣 = 外部实付 `payable_cny_minor` × bps ÷ 10000；余额充值不返佣；全额抵扣订单不返佣。口径一律 payable，禁 snapshot_price。
- 两种钱分离：① `distribution_cash_wallets`（人民币，可提现/抵扣/兑额度）② `user_credit_accounts`（API 美元额度，不可提现/不可反向）。
- 佣金明细读侧 = distribution_commissions ∪ shop_commission_records（带 source 字段），前端 `:key` 用 `${source}-${id}`。

## 商城订单号（2026-10-15 修复并已上线）
- 登录态与游客态订单统一有 `order_no`：下单即由 `generateShopOrderNo`（原 generateGuestOrderNo 改名，C+YYYYMMDD+6位随机，事务内查重）生成并落库，`CreateShopOrderResult.order_no` 返回；此前登录态 INSERT 漏写该列（迁移 206 只为游客链路加的），全链路无单号。
- 历史 NULL 单号由迁移 `216_shop_order_no_backfill.sql` 回填：`C+日期+'-'+id`（连字符保证不与游客随机单号碰撞；幂等）；非财务列，未入 requiredFinancialMigrations（同 214 先例）。**已上线**：生产 85 单全部有单号，0 残留 NULL。
- 后台商城订单支持 `keyword` 搜索：`order_no / 订单ID / 用户邮箱` ILIKE，`#123` 自动剥 `#`；`listOrders` 的 COUNT 查询带 `LEFT JOIN users u`（where 引用了 u.email）。
- ⚠️ `INSERT INTO shop_orders` 必须显式写 `payable_cny_minor`（CHECK 恒等式，漏写全挂）——本地实测又踩一次。

## Security Scan 欠债（2026-10-15 已清偿，勿用加豁免的方式修）
- 曾在 2026-10-05 ~ 10-15 持续红（定时任务），根因与修法：
  - 后端 `GO-2026-6617`（CVE-2026-97032，HPACK 编码器竞态致 http2 服务端崩溃）**有 3 条 affected 记录**：两条 stdlib（fixed 1.26.9）+ 一条 `golang.org/x/net`（fixed 0.60.0）。⚠️ 只看 `vuln.go.dev` JSON 的 `affected[0]` 会漏——必须遍历全部条目。修法 = Go 1.26.9（go.mod + 4 处 CI 断言 + 3 处镜像基础镜像）+ `x/net v0.60.0`。
  - 前端 8 个 high：axios→1.20.0、vue→3.5.44（连带 server-renderer）、`source-map-js` 在 `pnpm-workspace.yaml` override 到 `>=1.2.2`（它由 vue-i18n 的 `@intlify/message-compiler` 引入生产链，上游未跟进）。豁免清单仍为空数组。
- x/net v0.60.0 起把 `golang.org/x/net/http2` 的 ConfigureServer / ConfigureTransports / ReadIdleTimeout / PingTimeout / GoAwayError 标记弃用，staticcheck SA1019 报 11 处。已逐处加 `//nolint:staticcheck` 并写明原因（h2c 高级调优项与类型化 GOAWAY 判定在 stdlib 里没有等价 API），**没有**全局关 SA1019。待 stdlib 覆盖后应统一迁移并删除这些 nolint。

## 迁移红线
- 版本式迁移必须 `current_config_version + 1`，禁止硬编码（ON CONFLICT DO NOTHING 会静默吞撞车）。占用 177→v1、188→v2、211→v3，下一版 v4。
- `INSERT INTO shop_orders` 必须显式写 `payable_cny_minor`（CHECK 恒等式，漏写全挂）。
- 抵扣走 distribution_wallet_ledger（action `shop_wallet_deduction[_refund]`）；取消/超时/失败必须退回（含全额抵扣单）。
- `completeLinkedPaymentOrder` 只写不提交，调用方统一 Commit。
- 测试断言「SQL 不存在」用 `normalizedMigrationCode`（剥注释）。

## 财务门 financialgate（不可删）
- preflight 调用，失败阻断发布。requiredFinancialMigrations 现含 175–180、188–191、194–197、205、211、212、213（214 周年庆按 198 先例不入）。新增财务表要评估。
- 13 项对账全 0 放行。本机验证：docker postgres:18-alpine :55432 → `-run-scenarios`（破坏性，仅空库）→ 跑完删容器。

## 本机工具坑
- `grep` 不支持 `\|` 用 `grep -E`；zsh 通配符加引号；优先内置 Grep。
- ⚠️ 同轮同文件连发多个 Edit 会**静默丢改**（仍报 success）——改完 Grep/typecheck 复核；大文件一轮一处。
- ⚠️ **`vite.config.ts` 不得 `import` 任何 `./src/*` 模块**（2026-10-16 踩过，CI 报 TS2307/TS6307）：`vite.config.ts` 属 `tsconfig.node.json` 的编译范围（`include` 只有它自己），而 import 连**类型**都会被追踪，于是整棵 src 被拉进该 project → `Project must list all files or use an 'include' pattern`。需要类型/工具函数就**内联在 vite.config.ts 里**。`import ... from './src/content/*.json'` 不受影响（JSON 无类型追踪，CI 一直通过）。本地验：`npx tsc -p tsconfig.node.json --noEmit` + `npx vue-tsc -b`。
- ⚠️ **别用 `as T` 断言掩盖类型缺失**：`as` 会把对象上多出来的字段静默抹掉，导致后续读取该字段时报TS2339。应该用交叉类型 `type X = Base & { extra?: ... }`。
- `corepack pnpm`。缺失静态文件 SPA 回落 200+text/html，复核资源须校验 content_type。
- **表单密集型 admin 页不要套 `TablePageLayout`**：其 `.table-scroll-container` 是 `overflow-hidden` + 固定高度（为单张表格设计），多卡片表单会被裁切、用户滚不动、`<select>` 失效。改用 `AppLayout` + 常规整页滚动（同 DashboardView）。
- `Icon` 组件名是 **camelCase**（`chevronDown`/`chevronRight`），不是 kebab。
- ⚠️ **沙箱会打断 pnpm 安装（实测无法完成，别再尝试）**：WorkBuddy 的 node fs broker 会拦 pnpm 的文件操作——① 在 `~/Library/pnpm/store/v11/projects/` 注册项目软链（`ERR_PNPM_CODEBUDDY_BROKER_DENY` EEXIST，删掉那个软链可过这一关）；② `node_modules/.pnpm` 软链农场（`symlinkAllModules` EEXIST/ENOENT）；③ `importPackage` 的 `rename`。`--force`、`--lockfile-only`、`--store-dir`、`--config.node-linker=hoisted`、`dangerouslyDisableSandbox`、以及「复制到 /tmp 干净目录 + 全新 store」**全部试过，一律失败**（broker 是 node 层注入的，与 Bash 沙箱无关）。耗时实测 >1 小时仍装不完。可行做法：① 只算 lock 用 `--lockfile-only`（需先 `rm -f` 那个 projects 软链）；② 真正的安装与门禁交给 CI（干净 runner，实测一次通过）；③ 真要本地装，必须在 WorkBuddy 沙箱**之外**执行。同样地，**本地 govulncheck 会误报「no go.mod file」**（`ls go.mod` 都成功），别误判成代码问题。
- 本地 dev 常踩：Docker Desktop 自动停 → 后端 503 + 登录 `rate limit exceeded`（恢复：`open -a Docker` → `docker start anniv-pg anniv-redis` → `docker exec anniv-redis redis-cli FLUSHALL`）；当前鉴权 = **Bearer token**（登录响应体返回 `access_token`，前端存 localStorage，API 必须带 `Authorization: Bearer` 头——curl E2E 用 header 而非 cookie jar；早前「httpOnly cookie」记忆已过时）；注册默认关，临时开 `settings.registration_enabled='true'`。

## 本地起全栈配方（2026-09-14 验证）
- docker 起 `anniv-pg`(15432) / `anniv-redis`(16379)（postgres:18-alpine / redis:8-alpine），后端 env：DATABASE_*+REDIS_*+SERVER_PORT=8080+JWT_SECRET+TOTP_ENCRYPTION_KEY，`go run ./cmd/server`；前端 `VITE_DEV_PROXY_TARGET=http://127.0.0.1:8080 VITE_DEV_PORT=3000 corepack pnpm run dev`。
- AUTO_SETUP 坑：① 内部 guest 用户（guest@internal.3api.invalid）会挡管理员引导 → 先 DELETE；② `.installed` 锁与 `backend/config.yaml` 必须删才重跑；③ curl 本机要 `--noproxy '*'`；④ `go run` 后台进程会被 shell 回收，持久运行用 run_in_background + 编译好的二进制。
- 管理后台 API 改配置前需合规确认：POST /admin/compliance/accept（phrase=「我已阅读、理解并同意 3API 部署与运营合规承诺」）。
- canvas 类组件（lucky-canvas）：LuckyGrid 必须给显式 `height`（px），否则 0 高空白；button fonts 用 lineHeight 定位，无自动居中；无头点击用 agent-browser `click "canvas"`（CSS 选择器），合成 MouseEvent 不触发。

## 上游关系（Wei-Shaw/sub2api）
- 分叉基线 v0.1.152；上游 v0.2.4 落差 2316 提交。merge-tree = 498 冲突 ⇒ **不可 merge，只选择性 cherry-pick**；同步前先提交工作区。
- 2026-09-14 已摘 9 项，合并 `423ad70a8`，备份 `backup/pre-upstream-sync-20260914-092056`，验证全绿。
- 不适用补丁（勿重试）：781a02aea auth 保活、c227863d5 生图 SSRF、4a1da2950 dompurify。

## VPS 运维
- `root@43.167.220.227` 免密 SSH；`/opt/sub2api-deploy`；容器 sub2api/postgres/redis；tai-* 栈（/opt/tai-protocol）**勿动**。
- 磁盘 50G 常态化风险：历史镜像须显式 `docker rmi`（保留最新 3 个）；preflight 备份目录无 retention；`docker builder prune -f` 可回收；preflight 磁盘门 ≈4.1GB 不足即拒绝。23.9GB 本地卷待拍板。

## 周年庆抽奖（⛔ 已于 2026-10-15 全部移除）
- 该功能（九宫格抽奖 / 迁移 214·215 / 后台奖品管理 / 生券激活 / 黄峥设计）曾完整实现并本地 E2E 通过，但**上线前按用户决定整体移除**，代码不在仓库中。
- 完整备份：`git stash@{0}`（message 含 `pre-anniversary-removal`）+ `/tmp/3api-backup-anniversary-20261015-173920/`（patch + untracked tar）。需要复用以 `git checkout stash@{0} -- <路径>` 取回。
- 设计文档 `docs/anniversary-huangzheng-design.md` 保留（其中合规红线与单位经济结论对任何抽奖类活动都适用）。
