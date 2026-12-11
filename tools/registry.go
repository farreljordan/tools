// Package tools is the one registration file. Adding a tool means adding its
// import and one line in All. Deleting a tool means deleting that line and its
// folder; the shell does not know either exists.
package tools

import (
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools/base64"
	json "github.com/farreljordan/tools/tools/json"
)

// All returns the rail order. Files are optional JSON documents to open at
// startup.
//
// The five Stage-1 contract stubs are not part of the default product. Build
// with -tags stubtools to register them for the G0 gate.
func All(files ...string) []tool.Tool {
	tools := []tool.Tool{
		json.New(files...),
		base64.New(),
	}
	return append(tools, extra()...)
}
