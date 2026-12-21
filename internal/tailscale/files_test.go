package tailscale

import (
	"bytes"
	"strings"
	"testing"
)

func TestReportSizeBeforeParsing(t *testing.T) {
	for _, size := range []int{0, 255, 256, 257, 4096} {
		src := bytes.NewBufferString(strings.Repeat("a", size))
		data, err := readReport(src)
		if size <= 256 {
			if err != nil || len(data) != size {
				t.Fatalf("%d: %v %q", size, err, data)
			}
		} else if err == nil || !strings.Contains(err.Error(), "256") || data != nil || src.Len() != size-257 {
			t.Fatalf("partial or unbounded read for %d bytes: %v %q", size, err, data)
		}
	}
}
