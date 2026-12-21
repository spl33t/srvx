package platform

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestClipboardFallback(t *testing.T) {
	for _, tc := range []struct {
		name, text, calls                      string
		files, failFiles, failText, cancel, ok bool
	}{
		{"files", "script", "f", true, false, false, false, true},
		{"fallback", "script", "ft", true, true, false, false, true},
		{"both failed", "script", "ft", true, true, true, false, false},
		{"empty fallback", "", "f", true, true, false, false, false},
		{"only text", "script", "t", false, false, false, false, true},
		{"empty", "", "", false, false, false, false, false},
		{"cancelled", "script", "f", true, true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var files []string
			if tc.files {
				files = []string{"file"}
			}
			calls := ""
			copied, err := copyClipboard(ctx, io.Discard, files, tc.text, func(context.Context, []string) error {
				calls += "f"
				if tc.cancel {
					cancel()
				}
				if tc.failFiles {
					return errors.New("files")
				}
				return nil
			}, func(_ context.Context, s string) error {
				calls += "t"
				if s == "" || s != tc.text {
					t.Fatal("incorrect text")
				}
				if tc.failText {
					return errors.New("text")
				}
				return nil
			})
			if calls != tc.calls || copied != (tc.files && !tc.failFiles) || (err == nil) != tc.ok || errors.Is(err, context.Canceled) != tc.cancel {
				t.Fatalf("%s %v %v", calls, copied, err)
			}
		})
	}
}
