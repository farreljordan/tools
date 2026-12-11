// Command tools is a single-window container for small, fast desktop tools.
//
// The shell is the product: it owns the window, rail, routing, keyboard focus,
// theme and the one global search field. Tools are plugins behind
// internal/tool.Tool, registered in tools/registry.go.
package main

import (
	"log"
	"os"

	"github.com/farreljordan/tools/internal/shell"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools"
)

func main() {
	reg := tool.NewRegistry()
	for _, t := range tools.All(os.Args[1:]...) {
		reg.Register(t)
	}
	if err := shell.Run(reg); err != nil {
		log.Fatal(err)
	}
}
