//go:build linux || darwin

package winrmcmd

import "context"

func trustedHTTPHost(context.Context, string) bool { return false }
