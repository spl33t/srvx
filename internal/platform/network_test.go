package platform

import (
	"context"
	"testing"
)

func TestTCPCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if TCPAvailable(ctx, "192.0.2.1", 22, 0) {
		t.Fatal("TCP check returned success for a canceled context")
	}
}
