-- 216: 回填历史商城订单的 order_no
-- 背景：order_no 列（迁移 206）原本只服务「免登录下单」链路，登录态订单从未写入该列，
-- 导致用户在下单页/支付成功页/我的订单里都拿不到商城订单号，后台也无法按单号检索。
-- 本迁移为所有历史 NULL 订单补一个确定性单号，与代码侧的修复（登录态下单即生成单号）配套。
--
-- 单号格式：C + 下单日期(YYYYMMDD) + '-' + 订单ID，例如 C20250612-1234。
-- 唯一性论证：
--   1) 订单 ID 主键唯一 ⇒ 同日内不重号；
--   2) 连字符 '-' 永不出现在游客随机单号里（游客单号 = C + 日期 + 6 位字母数字，
--      字母表为 ABCDEFGHJKLMNPQRSTUVWXYZ23456789，无连字符）⇒ 不会与游客单号碰撞；
--   3) 满足迁移 206 建的部分唯一索引 uq_shop_orders_order_no。
--
-- 幂等：只更新 order_no IS NULL 的行，可重复执行。

UPDATE shop_orders
SET order_no = 'C' || to_char(created_at, 'YYYYMMDD') || '-' || id::text,
    updated_at = NOW()
WHERE order_no IS NULL;
