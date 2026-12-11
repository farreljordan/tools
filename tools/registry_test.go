//go:build !stubtools

package tools

import "testing"

func TestDefaultRailIsRealToolsOnly(t *testing.T) {
	all := All()
	if len(all) != 2 || all[0].ID() != "json" || all[1].ID() != "base64" {
		t.Fatalf("default tools = %v, want json and base64", ids(all))
	}
}

func ids[T interface{ ID() string }](all []T) []string {
	out := make([]string, len(all))
	for i, t := range all {
		out[i] = t.ID()
	}
	return out
}
