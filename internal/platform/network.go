package platform

import (
	"context"
	"net"
	"strconv"
	"time"
)

func DialTCP(ctx context.Context, server string, port int, timeout time.Duration) (net.Conn, error) {
	return (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", net.JoinHostPort(server, strconv.Itoa(port)))
}

func TCPAvailable(ctx context.Context, server string, port int, timeout time.Duration) bool {
	conn, err := DialTCP(ctx, server, port, timeout)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}
