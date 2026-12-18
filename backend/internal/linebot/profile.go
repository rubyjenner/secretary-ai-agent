package linebot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// DisplayName returns the LINE display name of a user who is a friend of the OA.
func DisplayName(ctx context.Context, accessToken, userID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.line.me/v2/bot/profile/"+url.PathEscape(userID), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("line profile: status %d", resp.StatusCode)
	}
	var out struct {
		DisplayName string `json:"displayName"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.DisplayName, nil
}
