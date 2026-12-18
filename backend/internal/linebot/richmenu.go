package linebot

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

//go:embed assets/richmenu_secretary.png
var secretaryMenuPNG []byte

// SecretaryMenuImage is the 2500x1686 picture of the secretary OA's Rich menu.
func SecretaryMenuImage() []byte { return secretaryMenuPNG }

// Base URLs are variables so tests can point them at a fake server.
var (
	apiBase     = "https://api.line.me"
	apiDataBase = "https://api-data.line.me"
)

// MenuButton is one tappable area; tapping it sends Text as a chat message.
type MenuButton struct{ Label, Text string }

// SecretaryMenuName is how we recognise (and replace) our own menu.
const SecretaryMenuName = "secretary-menu-v1"

// SecretaryButtons are the six buttons in picture order (3 columns x 2 rows).
// The texts must equal the menu words the secretary bot already understands.
var SecretaryButtons = []MenuButton{
	{"Sales Campaign", "Sales Campaign"}, {"Training", "Training"}, {"Documents", "Documents"},
	{"Application", "Application"}, {"Appointment", "Appointment"}, {"Q&A", "Q&A"},
}

// menuBody builds the Rich menu definition for a 3x2 grid on a 2500x1686 picture.
func menuBody(name string, buttons []MenuButton) map[string]any {
	const w, h = 2500, 1686
	colW := []int{833, 833, 834}
	areas := make([]map[string]any, 0, len(buttons))
	for i, b := range buttons {
		col, row := i%3, i/3
		x := 0
		for c := 0; c < col; c++ {
			x += colW[c]
		}
		areas = append(areas, map[string]any{
			"bounds": map[string]int{"x": x, "y": row * (h / 2), "width": colW[col], "height": h / 2},
			"action": map[string]any{"type": "message", "label": b.Label, "text": b.Text},
		})
	}
	return map[string]any{
		"size":        map[string]int{"width": w, "height": h},
		"selected":    true,
		"name":        name,
		"chatBarText": "เมนู",
		"areas":       areas,
	}
}

func lineDo(ctx context.Context, token, method, url, contentType string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("line api %s %s: status %d", method, url, resp.StatusCode)
	}
	return data, nil
}

// InstallRichMenu replaces our earlier menu named `name` (if any) with a new one:
// create, upload the picture, and make it the default menu for everyone who adds the OA.
// It returns the new menu id.
func InstallRichMenu(ctx context.Context, token, name string, buttons []MenuButton, png []byte) (string, error) {
	// Remove older copies with our name so repeated installs do not pile up (LINE keeps 1000 max).
	if data, err := lineDo(ctx, token, http.MethodGet, apiBase+"/v2/bot/richmenu/list", "", nil); err == nil {
		var list struct {
			Menus []struct {
				ID   string `json:"richMenuId"`
				Name string `json:"name"`
			} `json:"richmenus"`
		}
		if json.Unmarshal(data, &list) == nil {
			for _, m := range list.Menus {
				if m.Name == name {
					_, _ = lineDo(ctx, token, http.MethodDelete, apiBase+"/v2/bot/richmenu/"+m.ID, "", nil)
				}
			}
		}
	} else {
		return "", fmt.Errorf("list rich menus: %w", err)
	}
	payload, err := json.Marshal(menuBody(name, buttons))
	if err != nil {
		return "", err
	}
	data, err := lineDo(ctx, token, http.MethodPost, apiBase+"/v2/bot/richmenu", "application/json", payload)
	if err != nil {
		return "", fmt.Errorf("create rich menu: %w", err)
	}
	var created struct {
		ID string `json:"richMenuId"`
	}
	if err := json.Unmarshal(data, &created); err != nil || created.ID == "" {
		return "", fmt.Errorf("create rich menu: no id in response")
	}
	if _, err := lineDo(ctx, token, http.MethodPost, apiDataBase+"/v2/bot/richmenu/"+created.ID+"/content", "image/png", png); err != nil {
		_, _ = lineDo(ctx, token, http.MethodDelete, apiBase+"/v2/bot/richmenu/"+created.ID, "", nil)
		return "", fmt.Errorf("upload rich menu image: %w", err)
	}
	if _, err := lineDo(ctx, token, http.MethodPost, apiBase+"/v2/bot/user/all/richmenu/"+created.ID, "", nil); err != nil {
		return "", fmt.Errorf("set default rich menu: %w", err)
	}
	return created.ID, nil
}
