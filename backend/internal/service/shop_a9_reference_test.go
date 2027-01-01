package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestA9ReferenceValidation(t *testing.T) {
	for input, want := range map[string]string{"": "", " 0.00123000 ": "0.00123", "10.00": "10", "0.000000000001": "0.000000000001", "9999999.123456789012": "9999999.123456789012"} {
		got, err := normalizeShopA9Rate(input)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	for _, bad := range []string{"0", "0.000", "-1", "1e3", "1.", "1,5", "NaN", "0.0000000000001", "10000000", "001", "1 USDT"} {
		_, err := normalizeShopA9Rate(bad)
		require.Error(t, err, bad)
	}
}

func TestA9ReferenceIsIndependent(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	svc := &ShopService{db: db}
	ctx := context.Background()
	for _, e := range []error{sql.ErrNoRows, errors.New("offline")} {
		mock.ExpectQuery("SELECT value FROM settings WHERE key").WithArgs(shopA9ReferenceKey).WillReturnError(e)
		r, err := svc.GetA9Reference(ctx)
		require.Equal(t, e == sql.ErrNoRows, err == nil)
		require.Empty(t, r.USDTPerA9)
	}
	_, err = svc.SetA9Reference(ctx, "0")
	require.Error(t, err)
	for _, value := range []string{"0.014", "1", ""} {
		mock.ExpectExec("INSERT INTO settings .*ON CONFLICT").WithArgs(shopA9ReferenceKey, value).WillReturnResult(sqlmock.NewResult(1, 1))
		got, err := svc.SetA9Reference(ctx, value)
		require.NoError(t, err)
		require.Equal(t, value, got.USDTPerA9)
		mock.ExpectQuery("SELECT value FROM settings WHERE key").WithArgs(shopA9ReferenceKey).WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(value))
		read, err := svc.GetA9Reference(ctx)
		require.NoError(t, err)
		require.Equal(t, got, read)
	}
	mock.ExpectClose()
	require.NoError(t, db.Close())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestA9ReferencePostgres18(t *testing.T) {
	db := a9IsolatedPG18(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `
CREATE TABLE settings (key VARCHAR(100) NOT NULL UNIQUE, value TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
CREATE TABLE a9_payment_settings (tenant_id INT, enabled BOOLEAN, cny_per_a9 NUMERIC(30,12), round_increment_raw BIGINT);
INSERT INTO a9_payment_settings VALUES (1, true, 0.03, 10000000);`)
	require.NoError(t, err)
	svc := &ShopService{db: db}
	r, err := svc.GetA9Reference(ctx)
	require.NoError(t, err)
	require.Empty(t, r.USDTPerA9)
	override := int64(550000000000)
	for _, value := range []string{"0.000001234567", "0.1", ""} {
		_, err := svc.SetA9Reference(ctx, value)
		require.NoError(t, err)
		got, err := svc.GetA9Reference(ctx)
		require.NoError(t, err)
		require.Equal(t, value, got.USDTPerA9)
		products := []ShopProduct{{PriceCNYMinor: 100}, {PriceCNYMinor: 100, PriceA9OverrideRaw: &override}}
		require.NoError(t, svc.decorateShopProductsA9(ctx, products))
		require.Equal(t, int64(33340000000), products[0].PriceA9Raw)
		require.Equal(t, override, products[1].PriceA9Raw)
	}
}
