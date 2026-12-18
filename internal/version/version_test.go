package version

import "testing"

func TestReleaseVersionsUseSemanticOrdering(t *testing.T) {
	for _, tc := range []struct {
		candidate, current string
		newer              bool
	}{
		{"v1.10.0", "v1.9.9", true}, {"v1.2.3", "v1.2.3", false},
		{"v1.2.2", "v1.2.3", false}, {"v1.2.3", "dev", true},
		{"v1.2.3", "v2.0.0-rc.1", false}, {"v2.0.0", "v2.0.0-rc.1", true},
		{"../../file", "dev", false}, {"v1", "dev", false},
	} {
		if got := Newer(tc.candidate, tc.current); got != tc.newer {
			t.Fatalf("newer(%q, %q) = %v", tc.candidate, tc.current, got)
		}
	}
}
