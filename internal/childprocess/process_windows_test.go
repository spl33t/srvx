package childprocess

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBatchShimKeepsArgumentsLiteral(t *testing.T) {
	args := helperCommand(t, "output")
	shim := filepath.Join(t.TempDir(), "batch shim & space.cmd")
	script := "@echo off\r\n\"" + args[0] + "\" -test.run=TestChildHelper -- output %*\r\n"
	if err := os.WriteFile(shim, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	literal := []string{"", "plain", "with space", `quote"value`, `trailing\`, "a&b", "%PATH%", "!VALUE!", "^caret", "x|y", "(value)", "--project"}
	var output, diagnostic bytes.Buffer
	err := Run(t.Context(), Options{Args: append([]string{shim}, literal...), Stdout: &output, Stderr: &diagnostic}, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatalf("batch shim failed: %v; %s", err, &diagnostic)
	}
	var got struct{ Args []string }
	if err := json.Unmarshal(output.Bytes(), &got); err != nil || !slices.Equal(got.Args, literal) {
		t.Fatalf("batch arguments changed: %s; %v", &output, err)
	}
	if diagnostic.Len() != 0 {
		t.Fatal("batch arguments executed shell commands")
	}
	for _, invalid := range []string{"line\nbreak", "line\rbreak", "a\x00b"} {
		if _, err := command([]string{shim, invalid}); err == nil {
			t.Fatal("batch control characters accepted")
		}
	}
}
