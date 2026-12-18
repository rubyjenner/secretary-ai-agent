package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"secretary-ai-agent/backend/internal/config"
)

// A tiny read-only Google Sheets client using a service account (standard library only).
// The sheet is NOT public: the owner shares it (Viewer) with the service account's e-mail address.

type sheetsClient struct {
	httpc    *http.Client
	email    string
	tokenURI string
	key      *rsa.PrivateKey
	sheetID  string
	tab      string
	baseURL  string // https://sheets.googleapis.com, replaced in tests

	mu    sync.Mutex
	token string
	exp   time.Time
}

type saKey struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// newSheetsClient returns nil, nil when the sheet is simply not configured yet.
func newSheetsClient(cfg config.Config) (*sheetsClient, error) {
	if strings.TrimSpace(cfg.GoogleSheetID) == "" {
		return nil, nil
	}
	raw := strings.TrimSpace(cfg.GoogleSAJSON)
	if raw == "" && cfg.GoogleSAFile != "" {
		b, err := os.ReadFile(cfg.GoogleSAFile)
		if err != nil {
			return nil, fmt.Errorf("read service account file: %w", err)
		}
		raw = string(b)
	}
	if raw == "" {
		return nil, errors.New("GOOGLE_SHEET_ID is set but no service account key (GOOGLE_SERVICE_ACCOUNT_JSON or GOOGLE_SERVICE_ACCOUNT_FILE)")
	}
	return newSheetsClientFromKey(raw, cfg.GoogleSheetID, cfg.GoogleSheetTab)
}

func newSheetsClientFromKey(rawJSON, sheetID, tab string) (*sheetsClient, error) {
	var k saKey
	if err := json.Unmarshal([]byte(rawJSON), &k); err != nil {
		return nil, fmt.Errorf("service account key is not valid JSON: %w", err)
	}
	if k.ClientEmail == "" || k.PrivateKey == "" {
		return nil, errors.New("service account key has no client_email / private_key")
	}
	block, _ := pem.Decode([]byte(k.PrivateKey))
	if block == nil {
		return nil, errors.New("service account private_key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("service account private_key: %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("service account private_key is not an RSA key")
	}
	if k.TokenURI == "" {
		k.TokenURI = "https://oauth2.googleapis.com/token"
	}
	return &sheetsClient{
		httpc: &http.Client{Timeout: 15 * time.Second}, email: k.ClientEmail, tokenURI: k.TokenURI, key: rsaKey,
		sheetID: strings.TrimSpace(sheetID), tab: strings.TrimSpace(tab), baseURL: "https://sheets.googleapis.com",
	}, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// signJWT makes the signed request Google exchanges for an access token.
func (c *sheetsClient) signJWT(now time.Time) (string, error) {
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iss": c.email, "scope": "https://www.googleapis.com/auth/spreadsheets.readonly",
		"aud": c.tokenURI, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	signing := b64(head) + "." + b64(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + b64(sig), nil
}

func (c *sheetsClient) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.exp.Add(-time.Minute)) {
		return c.token, nil
	}
	assertion, err := c.signJWT(time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("google token: %w", err)
	}
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		return "", fmt.Errorf("google token: %s %s", out.Error, out.Description)
	}
	c.token = out.AccessToken
	c.exp = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	return c.token, nil
}

// values reads columns A..ZZ of the tab. render is FORMATTED_VALUE (as shown) or UNFORMATTED_VALUE
// (real numbers; dates come as serial day numbers).
func (c *sheetsClient) values(ctx context.Context, render string) ([][]any, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	rng := "A:ZZ"
	if c.tab != "" {
		rng = "'" + strings.ReplaceAll(c.tab, "'", "''") + "'!A:ZZ"
	}
	u := c.baseURL + "/v4/spreadsheets/" + url.PathEscape(c.sheetID) + "/values/" + url.PathEscape(rng) +
		"?majorDimension=ROWS&dateTimeRenderOption=SERIAL_NUMBER&valueRenderOption=" + render
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, c.explain(resp.StatusCode, string(body))
	}
	var out struct {
		Values [][]any `json:"values"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Values, nil
}

// explain turns Google's error into what the admin should do. Google sends the real reason in the body.
func (c *sheetsClient) explain(status int, body string) error {
	b := strings.ToLower(body)
	switch {
	case strings.Contains(b, "service_disabled") || strings.Contains(b, "accessnotconfigured") || strings.Contains(b, "has not been used in project"):
		return errors.New("ยังไม่ได้เปิด Google Sheets API ในโปรเจค Google Cloud ของ service account (คนสร้างโปรเจคต้องกด Enable ที่ APIs & Services > Library > Google Sheets API แล้วรอสักครู่)")
	case strings.Contains(b, "not supported for this document") || strings.Contains(b, "failed_precondition"):
		return errors.New("ไฟล์นี้ไม่ใช่ Google Sheet จริง (อาจเป็น Excel .xlsx ที่อัปโหลดไว้) เปิดไฟล์แล้วเลือก File > Save as Google Sheets แล้วใช้รหัสของไฟล์ใหม่")
	case status == http.StatusForbidden || strings.Contains(b, "permission_denied"):
		return fmt.Errorf("ชีตนี้ยังไม่ได้แชร์ให้ %s (ต้องแชร์ให้อีเมลนี้โดยตรงแบบ Viewer แชร์ให้คนอื่นไม่ช่วย)", c.email)
	case status == http.StatusNotFound:
		return errors.New("ไม่พบชีต: ตรวจ GOOGLE_SHEET_ID (รหัสระหว่าง /d/ กับ /edit ในลิงก์)")
	case status == http.StatusBadRequest && strings.Contains(b, "unable to parse range"):
		return errors.New("ไม่พบแท็บชื่อนี้: ตรวจ GOOGLE_SHEET_TAB ให้ตรงกับชื่อแท็บในชีตทุกตัวอักษร (หรือเว้นว่างเพื่อใช้แท็บแรก)")
	}
	return fmt.Errorf("google sheets: status %d", status)
}
