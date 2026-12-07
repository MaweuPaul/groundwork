package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"groundwork/internal/app"
	"groundwork/internal/config"
	"groundwork/internal/database"
	"groundwork/internal/logging"
	"groundwork/internal/repository"
	"groundwork/internal/routes"
)

func main() {
	cfg := config.Load()

	if err := logging.Setup(cfg.LogLevel, cfg.LogFormat); err != nil {
		log.Fatal(err)
	}

	// Database schema is managed via SQL migrations (go run ./cmd/migrate), not GORM AutoMigrate
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer database.Close(db)

	router := routes.New(app.New(cfg, db))

	go purgeDemoSandboxes(repository.NewDemoRepository(db))

	slog.Info("server starting", "port", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

// purgeDemoSandboxes deletes expired demo sandboxes now and every few minutes. While the host
// sleeps nothing runs, but expired sandboxes are already refused at sign-in, so a late purge
// only delays freeing the rows.
func purgeDemoSandboxes(demos repository.DemoRepository) {
	for {
		if n, err := demos.PurgeExpired(); err != nil {
			slog.Error("purge demo sandboxes", "error", err)
		} else if n > 0 {
			slog.Info("purged demo sandboxes", "count", n)
		}
		time.Sleep(5 * time.Minute)
	}
}
