# Works on macOS, Windows and Linux. Run the platform-specific targets on that OS.
# There is deliberately no cross-compile promise.

BIN_DIR := bin
APP := tools
ifeq ($(OS),Windows_NT)
EXE := .exe
MKDIR := if not exist $(BIN_DIR) mkdir $(BIN_DIR)
RM := rmdir /s /q
# -H windowsgui links the GUI subsystem so double-clicking the .exe does not
# open a console window behind the app.
GUI_LDFLAGS := -H windowsgui
else
EXE :=
MKDIR := mkdir -p $(BIN_DIR)
RM := rm -rf
GUI_LDFLAGS :=
endif

.PHONY: run build test fmt vet clean windows macos gates shots

run:
	go run .

build:
	$(MKDIR)
	go build -trimpath $(if $(GUI_LDFLAGS),-ldflags="$(GUI_LDFLAGS)",) -o $(BIN_DIR)/$(APP)$(EXE) .

test:
	go test ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	$(RM) $(BIN_DIR)

# Native targets. These intentionally fail when run on the wrong host.
windows:
ifeq ($(OS),Windows_NT)
	$(MKDIR)
	go build -trimpath -ldflags="-H windowsgui" -o $(BIN_DIR)/$(APP).exe .
else
	@echo "Build Windows on Windows: make build (or: go build -ldflags=\"-H windowsgui\" -o bin/tools.exe .)"
	@exit 1
endif

macos:
ifeq ($(shell uname -s),Darwin)
	$(MKDIR)
	go build -trimpath -o $(BIN_DIR)/$(APP) .
else
	@echo "Build macOS on macOS: make build (or: go build -o bin/tools .)"
	@exit 1
endif

# Linux/Xvfb measurement scripts; see docs/GATES.md.
gates:
	scripts/gates.sh

# Headless end-to-end workflow + screenshots (needs a GPU, no window system).
SHOTS_DIR ?= docs/shots
shots:
	TOOLS_SHOTS=$(abspath $(SHOTS_DIR)) go test ./internal/shell -run TestScreenshots -count=1 -v
