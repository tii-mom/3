//go:build unit

package service_test

import (
	"context"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestA9R2CheckoutPostgres18(t *testing.T) {
	db := service.A9LedgerCluster(t)
	require.NoError(t, repository.ApplyMigrations(context.Background(), db))
	c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	shop, pay, _ := service.A9LedgerServices(db, c, repository.NewUserRepository(c, db), repository.NewGroupRepository(c, db),
		repository.NewUserSubscriptionRepository(c), repository.NewRedeemCodeRepository(c))
	service.CheckA9Checkout(t, db, shop, pay)
}
