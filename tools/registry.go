// Package tools is the one registration file. Adding a tool means adding its
// import and one line below. Deleting a tool means deleting that line and its
// folder; the shell does not know either exists.
package tools

import (
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools/base64"
	"github.com/farreljordan/tools/tools/diff"
	"github.com/farreljordan/tools/tools/regex"
	"github.com/farreljordan/tools/tools/text"
	"github.com/farreljordan/tools/tools/uuid"
)

// All returns the rail order.
func All() []tool.Tool {
	return []tool.Tool{
		text.New(),
		diff.New(),
		base64.New(),
		regex.New(),
		uuid.New(),
	}
}
