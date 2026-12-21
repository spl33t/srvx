//go:build windows || darwin

package updater

import "context"

func systemPackage(context.Context, string) (string, error) { return "", nil }
