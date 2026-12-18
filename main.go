// Command tools is a single-window container for small, fast desktop tools.
//
// The shell is the product: it owns the window, rail, routing, keyboard focus,
// theme and the one global search field. Tools are plugins behind
// internal/tool.Tool, registered in tools/registry.go.
package main

import (
	"log"
	"os"

	"github.com/farreljordan/tools/internal/logging"
	"github.com/farreljordan/tools/internal/shell"
	"github.com/farreljordan/tools/internal/tool"
	"github.com/farreljordan/tools/tools"
)

func main() {
	if err := logging.Init(); err != nil {
		log.Printf("logging unavailable: %v", err)
	} else {
		defer logging.Close()
	}
	defer func() {
		if r := recover(); r != nil {
			logging.Panic(r)
			panic(r)
		}
	}()
	reg := tool.NewRegistry()
	for _, t := range tools.All(os.Args[1:]...) {
		reg.Register(t)
	}
	// The window closing (by the user, or after an in-app update started the
	// new version) ends the process; app.Main itself never returns.
	exit := func(err error) {
		code := 0
		if err != nil {
			log.Printf("tools: %v", err)
			code = 1
		}
		logging.Close()
		os.Exit(code)
	}
	if err := shell.Run(reg, exit); err != nil {
		log.Fatal(err)
	}
}
