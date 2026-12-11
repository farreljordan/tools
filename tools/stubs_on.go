//go:build stubtools

package tools

import (
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools/diff"
	"github.com/farreljordan/tools/tools/regex"
	"github.com/farreljordan/tools/tools/text"
	"github.com/farreljordan/tools/tools/uuid"
	"github.com/farreljordan/tools/tools/yaml"
)

// extra registers the five contract stubs for the G0 modularity gate. This
// file and the five folders can be deleted without touching the shell.
func extra() []tool.Tool {
	return []tool.Tool{
		text.New(),
		diff.New(),
		regex.New(),
		uuid.New(),
		yaml.New(),
	}
}
