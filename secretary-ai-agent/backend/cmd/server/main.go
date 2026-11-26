package main

import (
	"context"
	"log"

	"secretary-ai-agent/backend/internal/config"
	"secretary-ai-agent/backend/internal/db"
	"secretary-ai-agent/backend/internal/server"
)

func main() {
	cfg := config.Load()

	pool, err := db.Connect(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	app := server.New(cfg, pool)
	log.Printf("listening on %s (env=%s)", cfg.Addr, cfg.AppEnv)
	log.Fatal(app.Listen(cfg.Addr))
}
