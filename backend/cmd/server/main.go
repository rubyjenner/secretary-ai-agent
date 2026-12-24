package main

import (
	"context"
	"log"

	"secretary-ai-agent/backend/internal/config"
	"secretary-ai-agent/backend/internal/db"
	"secretary-ai-agent/backend/internal/secrets"
	"secretary-ai-agent/backend/internal/server"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	key, err := secrets.ParseKey(cfg.SecretKey)
	if err != nil {
		log.Fatalf("%v\n  generate one (PowerShell): $b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); [Convert]::ToBase64String($b)\n  then put it in .env as SECRET_KEY=...", err)
	}
	if err := secrets.Init(key); err != nil {
		log.Fatalf("init secrets: %v", err)
	}

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := server.EnsureSchema(ctx, pool); err != nil {
		log.Fatalf("ensure schema: %v", err)
	}
	if err := secrets.EncryptExistingChannels(ctx, pool); err != nil {
		log.Fatalf("encrypt existing channels: %v", err)
	}
	if err := server.BootstrapAdmin(ctx, pool, cfg.BootstrapAdminEmail, cfg.BootstrapAdminPassword); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}

	server.StartSupportJanitor(ctx, pool)

	app := server.New(cfg, pool, key)
	log.Printf("listening on %s (env=%s)", cfg.Addr, cfg.AppEnv)
	log.Fatal(app.Listen(cfg.Addr))
}
