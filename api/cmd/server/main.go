// Command server is the Life Manager HTTP API. For now it only knows the
// migrate subcommand; the real server arrives in ticket 003.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/db"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := migrate(context.Background()); err != nil {
			slog.Error("migrate failed", "err", err)
			os.Exit(1)
		}
		return
	}
	fmt.Println("lifemanager api")
}

func migrate(ctx context.Context) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is not set (copy .env.example to .env)")
	}
	if err := db.Migrate(ctx, dsn); err != nil {
		return err
	}
	slog.Info("migrations up to date")
	return nil
}
