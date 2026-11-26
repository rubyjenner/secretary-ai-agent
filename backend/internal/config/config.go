package config

import "os"

type Config struct {
	Addr        string
	DatabaseURL string
	AppEnv      string
	SecretKey   string
	// PublicWebURL is the public address of the web app (used in LINE replies).
	PublicWebURL string
}

func Load() Config {
	return Config{
		Addr:        get("ADDR", ":8080"),
		DatabaseURL: get("DATABASE_URL", "postgres://secretary:secretary@localhost:5432/secretary?sslmode=disable"),
		AppEnv:      get("APP_ENV", "dev"),
		SecretKey:   get("SECRET_KEY", ""),
		PublicWebURL: get("PUBLIC_WEB_URL", "http://localhost:5173"),
	}
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
