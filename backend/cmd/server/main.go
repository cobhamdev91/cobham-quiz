// Command server runs the Cobham Quiz HTTP/WebSocket backend and operational CLI subcommands.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/auth"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/modules/seed"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/logger"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	log := logger.New(cfg.LogLevel)

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	switch cmd {
	case "migrate":
		direction := "up"
		if len(os.Args) > 2 {
			direction = os.Args[2]
		}
		if err := database.RunMigrations(cfg.DatabaseURL, direction); err != nil {
			log.Error("migration failed", "direction", direction, "error", err)
			os.Exit(1)
		}
		log.Info("migration completed", "direction", direction)
	case "seed":
		pool, err := database.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("connect database failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		report, err := seed.Run(ctx, database.NewQueries(pool))
		if err != nil {
			log.Error("seed failed", "error", err)
			os.Exit(1)
		}
		log.Info("seed completed",
			"categories", report.CategoriesCount,
			"quiz_id", report.QuizID.String(),
			"topics", report.TopicsCount,
			"questions", report.QuestionsCount,
		)
	case "bootstrap-admin":
		pool, err := database.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("connect database failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		if err := auth.EnsureBootstrapAdmin(ctx, database.NewQueries(pool), cfg.BootstrapAdminEmail, cfg.BootstrapAdminUsername, cfg.BootstrapAdminPassword); err != nil {
			log.Error("bootstrap-admin failed", "error", err)
			os.Exit(1)
		}
		log.Info("bootstrap-admin ensured", "email", cfg.BootstrapAdminEmail)
	case "serve":
		log.Info("cobham-quiz server scaffold ready", "network_mode", cfg.NetworkMode)
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (expected: migrate, seed, bootstrap-admin, serve)\n", cmd)
		os.Exit(2)
	}
}
