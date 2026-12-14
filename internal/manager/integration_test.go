//go:build integration

package manager

import "testing"

// TestRealManagers queries every manager that is actually installed.
// Run with: go test -tags integration ./internal/manager
func TestRealManagers(t *testing.T) {
	tested := 0
	for _, m := range All() {
		if !Available(m) {
			t.Logf("skip %s: not installed", m.Name())
			continue
		}
		tested++
		names, err := m.Installed()
		if err != nil {
			t.Errorf("%s Installed: %v", m.Name(), err)
			continue
		}
		t.Logf("%s at %s: %d apps", m.Name(), m.Location(), len(names))
	}
	if tested == 0 {
		t.Skip("no package manager installed")
	}
}
