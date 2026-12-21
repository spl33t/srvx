package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPackageQueriesRequireFileOwnership(t *testing.T) {
	dir := t.TempDir()
	program := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	dpkg := program("dpkg-query", `[ "$1" = --search ] && [ "$2" = /usr/bin/srvx ]`)
	rpm := program("rpm", `[ "$1" = -qf ] && [ "$2" = /usr/bin/srvx ]`)
	notOwned := program("no-owner", "exit 1")
	missing := filepath.Join(dir, "absent")
	broken := program("broken", "exit 2")
	for _, tc := range []struct {
		dpkg, rpm, want string
		wantError       bool
	}{
		{dpkg, broken, "deb", false},
		{notOwned, rpm, "rpm", false},
		{missing, rpm, "rpm", false},
		{notOwned, notOwned, "", false},
		{broken, missing, "", true},
	} {
		got, err := packageForFile(t.Context(), "/usr/bin/srvx", tc.dpkg, tc.rpm)
		if got != tc.want || (err != nil) != tc.wantError {
			t.Errorf("%+v: %q, %v", tc, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := packageForFile(ctx, "/usr/bin/srvx", dpkg, rpm); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation: %v", err)
	}
	if got, err := systemPackage(ctx, filepath.Join(dir, "srvx")); got != "" || err != nil {
		t.Fatalf("queried package databases for portable copy: %q, %v", got, err)
	}
}
