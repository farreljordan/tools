# Works on macOS, Windows and Linux. Run the platform-specific targets on that OS.
# There is deliberately no cross-compile promise.

BIN_DIR := bin
APP := tools
ifeq ($(OS),Windows_NT)
EXE := .exe
MKDIR := if not exist $(BIN_DIR) mkdir $(BIN_DIR)
RM := rmdir /s /q
else
EXE :=
MKDIR := mkdir -p $(BIN_DIR)
RM := rm -rf
endif

.PHONY: run build test fmt vet clean windows macos gates

run:
	go run .

build:
	$(MKDIR)
	go build -trimpath -o $(BIN_DIR)/$(APP)$(EXE) .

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
	go build -trimpath -o $(BIN_DIR)/$(APP).exe .
else
	@echo "Build Windows on Windows: make build (or: go build -o bin/tools.exe .)"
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
