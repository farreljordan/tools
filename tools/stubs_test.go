//go:build stubtools

package tools

import "testing"

// TestFiveContractStubs is compiled only with -tags stubtools. It keeps the
// G0 claim measurable without shipping five empty tools in the rail.
func TestFiveContractStubs(t *testing.T) {
	all := All()
	if len(all) != 7 { // JSON + Base64 + five stubs
		t.Fatalf("tools = %d, want 7", len(all))
	}
	if all[0].ID() != "json" {
		t.Fatalf("first tool = %s", all[0].ID())
	}
	seen := map[string]bool{}
	for _, tl := range all {
		if seen[tl.ID()] {
			t.Fatalf("duplicate %s", tl.ID())
		}
		seen[tl.ID()] = true
	}
}
