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

.PHONY: run build test fmt vet clean windows macos gates shots app install uninstall

# ---- Installable app (icon, no console, shows up like any installed app) ----
# gogio is Gio's packager; keep its version in step with gioui.org in go.mod.
GIO_VERSION := v0.10.3
APP_NAME := Tools
APP_ID := com.farreljordan.tools
APP_VERSION ?= 1.0.0.1
DIST_DIR := dist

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

# make app        build dist/Tools.app (macOS) or dist\Tools.exe (Windows)
# make install    build, then install: /Applications on macOS; on Windows
#                 %LOCALAPPDATA%\Programs\Tools plus a Start menu shortcut
# make uninstall  remove what install added
ifeq ($(OS),Windows_NT)
app:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Version $(APP_VERSION)

install:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Version $(APP_VERSION)

uninstall:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Uninstall
else
GOGIO := $(shell go env GOPATH)/bin/gogio
INSTALL_DIR ?= /Applications
MAC_APP := $(DIST_DIR)/$(APP_NAME).app
PLIST := $(MAC_APP)/Contents/Info.plist

$(GOGIO):
	go install gioui.org/cmd/gogio@$(GIO_VERSION)

app: $(GOGIO)
	@test "$$(uname -s)" = Darwin || { echo "make app packages macOS only here; on Windows run scripts/install-windows.ps1"; exit 1; }
	rm -rf "$(MAC_APP)"
	$(GOGIO) -target macos -arch $(shell go env GOARCH) -appid $(APP_ID) -version $(APP_VERSION) -o "$(MAC_APP)" .
	@# gogio marks the bundle BNDL with no name; make it a proper application.
	plutil -replace CFBundlePackageType -string APPL "$(PLIST)"
	plutil -replace CFBundleName -string $(APP_NAME) "$(PLIST)"
	plutil -replace CFBundleDisplayName -string $(APP_NAME) "$(PLIST)"
	plutil -replace LSMinimumSystemVersion -string 11.0 "$(PLIST)"
	@# Re-sign ad hoc after editing Info.plist so macOS accepts the local build.
	codesign --force --deep --sign - "$(MAC_APP)"

install: app
	rm -rf "$(INSTALL_DIR)/$(APP_NAME).app"
	cp -R "$(MAC_APP)" "$(INSTALL_DIR)/"
	@echo "Installed $(INSTALL_DIR)/$(APP_NAME).app - open it from Launchpad, Spotlight or the Dock."

uninstall:
	rm -rf "$(INSTALL_DIR)/$(APP_NAME).app"
endif
