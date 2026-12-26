package eval

import "testing"

func TestAllGatesPass(t *testing.T) {
	for _, result := range Run() {
		if !result.Pass {
			t.Errorf("gate %q failed: %s", result.Name, result.Detail)
		}
	}
}
