package testutil

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Terminal(t *testing.T, input string) (*cli.IO, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = in.Close() })
	out, errs := new(bytes.Buffer), new(bytes.Buffer)
	console := cli.New(in, out, errs)
	console.Input.Reset(strings.NewReader(input))
	return console, out, errs
}
