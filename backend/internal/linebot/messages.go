package linebot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Message is one LINE message object (text, image, ...). Build it with Text, TextQuick or Image.
type Message map[string]any

// QuickReply is a button shown under a text message. Tapping it sends Text as the user's reply.
type QuickReply struct {
	Label string // at most 20 characters (longer labels are cut)
	Text  string
}

const contentURL = "https://api-data.line.me/v2/bot/message/%s/content"

// ErrTooLarge means the file a user sent is bigger than the limit we accept.
var ErrTooLarge = errors.New("linebot: content too large")

func Text(text string) Message {
	return Message{"type": "text", "text": text}
}

// TextQuick is a text message with quick reply buttons (LINE allows up to 13).
func TextQuick(text string, items ...QuickReply) Message {
	m := Text(text)
	if len(items) == 0 {
		return m
	}
	if len(items) > 13 {
		items = items[:13]
	}
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		label := []rune(it.Label)
		if len(label) > 20 {
			label = label[:20]
		}
		list = append(list, map[string]any{
			"type": "action",
			"action": map[string]any{
				"type":  "message",
				"label": string(label),
				"text":  it.Text,
			},
		})
	}
	m["quickReply"] = map[string]any{"items": list}
	return m
}

// Image sends a picture from a public HTTPS address (JPEG or PNG). LINE downloads it itself.
func Image(imageURL string) Message {
	return Message{"type": "image", "originalContentUrl": imageURL, "previewImageUrl": imageURL}
}

// Flex is a Flex Message (a designed card). altText is what a notification or an old LINE app shows.
func Flex(altText string, contents map[string]any) Message {
	alt := []rune(altText)
	if len(alt) > 400 {
		alt = alt[:400]
	}
	return Message{"type": "flex", "altText": string(alt), "contents": contents}
}

// Reply answers an event with any kind of message. Replies do not count toward the monthly quota.
func Reply(ctx context.Context, accessToken, replyToken string, msgs ...Message) error {
	if len(msgs) == 0 {
		return nil
	}
	if len(msgs) > 5 {
		msgs = msgs[:5]
	}
	return post(ctx, accessToken, replyURL, map[string]any{"replyToken": replyToken, "messages": msgs})
}

// GetContent downloads a file (for example a picture) the user sent in the chat.
func GetContent(ctx context.Context, accessToken, messageID string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(contentURL, url.PathEscape(messageID)), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("line content: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}
