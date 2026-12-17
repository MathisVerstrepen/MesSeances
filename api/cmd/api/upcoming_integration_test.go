package main

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"messeances/api/internal/dbtest"
)

func upcomingRuntimePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return dbtest.Pool(t)
}
