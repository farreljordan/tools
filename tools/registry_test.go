package tools

import (
	"strings"
	"testing"
)

func TestDefaultRailIsRealToolsOnly(t *testing.T) {
	all := All()
	want := "json base64 diff timestamp qr ports stacktrace"
	if got := strings.Join(ids(all), " "); got != want {
		t.Fatalf("default tools = %s, want %s", got, want)
	}
}

func ids[T interface{ ID() string }](all []T) []string {
	out := make([]string, len(all))
	for i, t := range all {
		out[i] = t.ID()
	}
	return out
}
