//go:build unit

package service_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestA9AuthPostgres18AtomicSignupAndBinding(t *testing.T) {
	service.CheckA9AuthPostgres(t, func(db *sql.DB) service.UserRepository {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		require.NoError(t, repository.ApplyMigrations(ctx, db))
		require.NoError(t, repository.ApplyMigrations(ctx, db))
		client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		return repository.NewUserRepository(client, db)
	})
}
