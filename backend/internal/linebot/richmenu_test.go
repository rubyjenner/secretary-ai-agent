package linebot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstallRichMenu(t *testing.T) {
	var calls []string
	var created map[string]any
	var uploaded int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("missing token on %s", r.URL.Path)
		}
		switch {
		case r.URL.Path == "/v2/bot/richmenu/list":
			io.WriteString(w, `{"richmenus":[{"richMenuId":"old1","name":"secretary-menu-v1"},{"richMenuId":"other","name":"mine"}]}`)
		case r.Method == "DELETE":
			io.WriteString(w, `{}`)
		case r.URL.Path == "/v2/bot/richmenu":
			b, _ := io.ReadAll(r.Body)
			json.Unmarshal(b, &created)
			io.WriteString(w, `{"richMenuId":"new1"}`)
		case strings.HasSuffix(r.URL.Path, "/content"):
			b, _ := io.ReadAll(r.Body)
			uploaded = len(b)
			if r.Header.Get("Content-Type") != "image/png" {
				t.Errorf("content type %q", r.Header.Get("Content-Type"))
			}
			io.WriteString(w, `{}`)
		case strings.HasPrefix(r.URL.Path, "/v2/bot/user/all/richmenu/"):
			io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	apiBase, apiDataBase = srv.URL, srv.URL
	defer func() { apiBase, apiDataBase = "https://api.line.me", "https://api-data.line.me" }()

	id, err := InstallRichMenu(context.Background(), "tok", SecretaryMenuName, SecretaryButtons, SecretaryMenuImage())
	if err != nil || id != "new1" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	want := []string{"GET /v2/bot/richmenu/list", "DELETE /v2/bot/richmenu/old1", "POST /v2/bot/richmenu",
		"POST /v2/bot/richmenu/new1/content", "POST /v2/bot/user/all/richmenu/new1"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v", calls)
	}
	if uploaded < 10000 || uploaded > 1<<20 {
		t.Errorf("image size %d not within LINE limits", uploaded)
	}
	areas := created["areas"].([]any)
	if len(areas) != 6 {
		t.Fatalf("areas = %d", len(areas))
	}
	// every area is inside the 2500x1686 picture and they do not overlap
	covered := 0
	for _, a := range areas {
		bd := a.(map[string]any)["bounds"].(map[string]any)
		x, y, w, h := int(bd["x"].(float64)), int(bd["y"].(float64)), int(bd["width"].(float64)), int(bd["height"].(float64))
		if x < 0 || y < 0 || x+w > 2500 || y+h > 1686 {
			t.Errorf("area outside picture: %v", bd)
		}
		covered += w * h
	}
	if covered != 2500*1686 {
		t.Errorf("areas cover %d of %d pixels", covered, 2500*1686)
	}
	if first := areas[5].(map[string]any)["action"].(map[string]any); first["text"] != "Q&A" {
		t.Errorf("6th button = %v", first)
	}
}

func TestInstallRichMenuFailureCleansUp(t *testing.T) {
	var deleted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/bot/richmenu/list":
			io.WriteString(w, `{"richmenus":[]}`)
		case r.URL.Path == "/v2/bot/richmenu" && r.Method == "POST":
			io.WriteString(w, `{"richMenuId":"n"}`)
		case strings.HasSuffix(r.URL.Path, "/content"):
			w.WriteHeader(400)
		case r.Method == "DELETE":
			deleted = true
			io.WriteString(w, `{}`)
		}
	}))
	defer srv.Close()
	apiBase, apiDataBase = srv.URL, srv.URL
	defer func() { apiBase, apiDataBase = "https://api.line.me", "https://api-data.line.me" }()
	if _, err := InstallRichMenu(context.Background(), "t", "x", SecretaryButtons, []byte("png")); err == nil || !deleted {
		t.Errorf("err=%v deleted=%v", err, deleted)
	}
}
