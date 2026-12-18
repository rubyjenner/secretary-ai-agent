package config

import (
	"os"
	"strings"
)

type Config struct {
	Addr        string
	DatabaseURL string
	AppEnv      string
	SecretKey   string
	// PublicWebURL is the public address of the web app (used in LINE replies).
	PublicWebURL string
	// PromptPayID receives customer payments (mobile number, 13-digit ID or e-wallet ID). Empty = no QR.
	PromptPayID string
	// TeamLineUserIDs are LINE user ids (as seen by the storefront OA) of team members who get
	// alerts about new requests, payment claims and new messages. Comma separated. Empty = no alerts.
	TeamLineUserIDs []string
	// Optional first admin, created at startup only when no platform admin exists yet.
	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	// Optional AI router (internal/server/airouter.go). Off unless all three are set and AI_ROUTER=on.
	AIRouter     bool
	AnthropicKey string
	AIModel      string
	// Employee-info OA reads its data from a Google Sheet through a read-only service account.
	GoogleSheetID  string
	GoogleSheetTab string // tab name; empty = the first tab
	GoogleSAJSON   string // the service account key file content (one line is fine)
	GoogleSAFile   string // or the path of that file
}

func Load() Config {
	return Config{
		Addr:                   get("ADDR", ":8080"),
		DatabaseURL:            get("DATABASE_URL", "postgres://secretary:secretary@localhost:5432/secretary?sslmode=disable"),
		AppEnv:                 get("APP_ENV", "dev"),
		SecretKey:              get("SECRET_KEY", ""),
		PublicWebURL:           get("PUBLIC_WEB_URL", "http://localhost:5173"),
		PromptPayID:            get("PROMPTPAY_ID", ""),
		TeamLineUserIDs:        splitList(get("TEAM_LINE_USER_IDS", "")),
		BootstrapAdminEmail:    get("BOOTSTRAP_ADMIN_EMAIL", ""),
		BootstrapAdminPassword: get("BOOTSTRAP_ADMIN_PASSWORD", ""),
		AIRouter:               get("AI_ROUTER", "off") == "on",
		AnthropicKey:           get("ANTHROPIC_API_KEY", ""),
		AIModel:                get("AI_MODEL", ""),
		GoogleSheetID:          get("GOOGLE_SHEET_ID", ""),
		GoogleSheetTab:         get("GOOGLE_SHEET_TAB", ""),
		GoogleSAJSON:           get("GOOGLE_SERVICE_ACCOUNT_JSON", ""),
		GoogleSAFile:           get("GOOGLE_SERVICE_ACCOUNT_FILE", ""),
	}
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
