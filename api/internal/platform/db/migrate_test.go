package db_test

import (
	"testing"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func TestMigratedDatabaseAnswersPing(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)

	got, err := store.New(pool).Ping(t.Context())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if got != 1 {
		t.Fatalf("Ping = %d, want 1", got)
	}
}
