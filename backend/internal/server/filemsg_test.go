package server

import "testing"

func TestIsFileMessage(t *testing.T) {
	for _, in := range []string{"image", "file", "video", "audio"} {
		if !isFileMessage(in) {
			t.Errorf("%q should be a file message", in)
		}
	}
	for _, in := range []string{"text", "sticker", "location", ""} {
		if isFileMessage(in) {
			t.Errorf("%q should not be a file message", in)
		}
	}
}
