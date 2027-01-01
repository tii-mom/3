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
