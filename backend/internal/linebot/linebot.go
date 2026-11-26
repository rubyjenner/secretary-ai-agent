// Package linebot is a tiny client for the LINE Messaging API (reply only, for now).
package linebot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type textMessage struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

// ReplyText answers an event with up to 5 text messages (LINE's limit per reply).
func ReplyText(ctx context.Context, accessToken, replyToken string, texts ...string) error {
	if len(texts) == 0 {
		return nil
	}
	if len(texts) > 5 {
		texts = texts[:5]
	}
	msgs := make([]textMessage, 0, len(texts))
	for _, t := range texts {
		msgs = append(msgs, textMessage{Type: "text", Text: t})
	}
	body, err := json.Marshal(map[string]any{"replyToken": replyToken, "messages": msgs})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.line.me/v2/bot/message/reply", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("line reply: status %d", resp.StatusCode)
	}
	return nil
}
