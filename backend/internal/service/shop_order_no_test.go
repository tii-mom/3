package service

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

// 登录态下单必须在事务内生成商城订单号并落库（回归：此前登录态订单 order_no 恒为 NULL，
// 用户在下单页/支付成功页/我的订单里都拿不到单号）。
func TestCreatePendingShopOrderGeneratesOrderNo(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	svc := NewShopService(db)

	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(int64(21)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .*recent_cancels.*recent_pending").WithArgs(int64(21), "user:21", sqlmock.AnyArg(), sqlmock.AnyArg(), checkoutCancelMax, checkoutBurstMax).
		WillReturnRows(sqlmock.NewRows([]string{"recent_cancels", "recent_pending"}).AddRow(0, 0))
	// 1) 锁商品行
	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT name, description, image_url, product_type, price_cny_minor, original_price_cny_minor,
       grant_usd_amount::text, stock_quantity, commission_bps, status
FROM shop_products
WHERE tenant_id = 1 AND id = $1 AND deleted_at IS NULL
FOR UPDATE`)).
		WithArgs(int64(55)).
		WillReturnRows(sqlmock.NewRows([]string{
			"name", "description", "image_url", "product_type", "price_cny_minor", "original_price_cny_minor",
			"grant_usd_amount", "stock_quantity", "commission_bps", "status",
		}).AddRow("测试商品", "描述", "/img.png", ShopProductTypeVirtual,
			int64(1299), int64(1599), "0", nil, int64(500), "published"))
	// 2) 事务内生成订单号：先查重
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM shop_orders WHERE order_no = $1`)).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	// 3) INSERT 必须带上 order_no
	mock.ExpectQuery(regexp.QuoteMeta(`
INSERT INTO shop_orders (tenant_id, user_id, product_id, snapshot_name, snapshot_description, snapshot_image_url,
    snapshot_product_type, snapshot_price_cny_minor, snapshot_grant_usd_amount, snapshot_commission_bps, payable_cny_minor, order_no)
VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $7, $10)
RETURNING id`)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(88)))
	mock.ExpectCommit()

	shopOrderID, orderNo, payableMinor, appliedMinor, err := svc.createPendingShopOrder(context.Background(), 21, 55, false)
	require.NoError(t, err)
	require.Equal(t, int64(88), shopOrderID)
	require.Equal(t, int64(1299), payableMinor)
	require.Zero(t, appliedMinor)
	// 单号格式：C + 8 位日期 + 6 位随机（字母表排除 I/O/0/1），与游客链路同一生成器
	require.Regexp(t, regexp.MustCompile(`^C\d{8}[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{6}$`), orderNo)
	require.NoError(t, mock.ExpectationsWereMet())
}

// 后台订单列表关键词搜索：命中 订单号 / 订单 ID / 邮箱，且 COUNT 与 SELECT 共用同一 where。
func TestAdminListOrdersKeywordSearch(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	svc := NewShopService(db)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM shop_orders o LEFT JOIN users u ON u.id = o.user_id WHERE o.tenant_id = 1 AND (COALESCE(o.order_no, '') ILIKE $1 OR CAST(o.id AS TEXT) ILIKE $1 OR u.email ILIKE $1)`)).
		WithArgs("%C2025%").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	// SELECT 断言落到独有的 ORDER BY 片段；返回 0 行，避免构造 30 列扫描数据
	mock.ExpectQuery(regexp.QuoteMeta(`ORDER BY o.created_at DESC`)).
		WithArgs("%C2025%", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	items, total, err := svc.AdminListOrders(context.Background(), 1, 50, "C2025")
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Empty(t, items)
	require.NoError(t, mock.ExpectationsWereMet())
}

// 管理员粘贴前端展示的 "#123" 也能搜：# 前缀被剥掉后按 ID 模糊匹配。
func TestAdminListOrdersKeywordStripsHashPrefix(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	svc := NewShopService(db)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM shop_orders o LEFT JOIN users u ON u.id = o.user_id WHERE o.tenant_id = 1 AND (COALESCE(o.order_no, '') ILIKE $1 OR CAST(o.id AS TEXT) ILIKE $1 OR u.email ILIKE $1)`)).
		WithArgs("%88%").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta(`ORDER BY o.created_at DESC`)).
		WithArgs("%88%", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	items, total, err := svc.AdminListOrders(context.Background(), 1, 50, "#88")
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, items)
	require.NoError(t, mock.ExpectationsWereMet())
}
