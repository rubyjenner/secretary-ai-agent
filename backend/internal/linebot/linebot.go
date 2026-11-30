// Package linebot is a tiny client for the LINE Messaging API (reply and push, text only).
package linebot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	replyURL = "https://api.line.me/v2/bot/message/reply"
	pushURL  = "https://api.line.me/v2/bot/message/push"
)

type textMessage struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

// LINE allows at most 5 messages per request.
func toMessages(texts []string) []textMessage {
	if len(texts) > 5 {
		texts = texts[:5]
	}
	msgs := make([]textMessage, 0, len(texts))
	for _, t := range texts {
		msgs = append(msgs, textMessage{Type: "text", Text: t})
	}
	return msgs
}

// ReplyText answers an event. Replies do not count toward the monthly message quota.
func ReplyText(ctx context.Context, accessToken, replyToken string, texts ...string) error {
	msgs := toMessages(texts)
	if len(msgs) == 0 {
		return nil
	}
	return post(ctx, accessToken, replyURL, map[string]any{"replyToken": replyToken, "messages": msgs})
}

// PushText sends a message to a user on our own initiative. Push messages DO count
// toward the OA's monthly message quota, so use them sparingly.
func PushText(ctx context.Context, accessToken, to string, texts ...string) error {
	msgs := toMessages(texts)
	if len(msgs) == 0 {
		return nil
	}
	return post(ctx, accessToken, pushURL, map[string]any{"to": to, "messages": msgs})
}

func post(ctx context.Context, accessToken, url string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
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
		return fmt.Errorf("line api %s: status %d", url, resp.StatusCode)
	}
	return nil
}
