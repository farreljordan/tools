// Package tools is the one registration file. Adding a tool means adding its
// import and one line in All. Deleting a tool means deleting that line and its
// folder; the shell does not know either exists.
package tools

import (
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools/base64"
	"github.com/farreljordan/tools/tools/diff"
	json "github.com/farreljordan/tools/tools/json"
	"github.com/farreljordan/tools/tools/ports"
	"github.com/farreljordan/tools/tools/qr"
	"github.com/farreljordan/tools/tools/stacktrace"
	"github.com/farreljordan/tools/tools/timestamp"
)

// All returns the rail order. Files are optional JSON documents to open at
// startup.
func All(files ...string) []tool.Tool {
	return []tool.Tool{
		json.New(files...),
		base64.New(),
		diff.New(),
		timestamp.New(),
		qr.New(),
		ports.New(),
		stacktrace.New(),
	}
}
