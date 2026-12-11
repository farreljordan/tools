//go:build !stubtools

package tools

import "github.com/farreljordan/tools/internal/tool"

// extra is empty in the shipped app. The rail contains only real tools.
func extra() []tool.Tool { return nil }
