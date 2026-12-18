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

.PHONY: run build test fmt vet clean windows macos gates shots app install uninstall package dmg installer

# ---- Installable app (icon, no console, shows up like any installed app) ----
# gogio is Gio's packager; keep its version in step with gioui.org in go.mod.
GIO_VERSION := v0.10.3
APP_NAME := Tools
APP_ID := com.farreljordan.tools
DIST_DIR := dist

# ---- Versioning ----
# A release is a git tag vMAJOR.MINOR.PATCH on the commit being built. Builds
# from an untagged commit report "dev" and never offer updates. Override with
# make app VERSION=v1.2.3. See "Releasing" in the README.
VERSION ?= $(or $(firstword $(shell git tag --points-at HEAD --list "v*" --sort=-v:refname)),dev)
# gogio wants major.minor.patch.build (no "v", no -prerelease suffix).
APP_VERSION ?= $(if $(filter v%,$(VERSION)),$(firstword $(subst -, ,$(patsubst v%,%,$(VERSION)))).1,0.0.0.1)
VERSION_LDFLAGS := -X github.com/farreljordan/tools/internal/version.Version=$(VERSION)
ARCH ?= $(shell go env GOARCH)

run:
	go run .

build:
	$(MKDIR)
	go build -trimpath -ldflags="$(GUI_LDFLAGS) $(VERSION_LDFLAGS)" -o $(BIN_DIR)/$(APP)$(EXE) .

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

# make app        build the app: dist/Tools.app (macOS), dist\Tools.exe
#                 (Windows), dist/Tools/ (Linux: program, icon, menu entry)
# make install    build, then install like any other app: /Applications on
#                 macOS; %LOCALAPPDATA%\Programs\Tools plus a Start menu
#                 shortcut on Windows; ~/.local with a menu entry on Linux
# make uninstall  remove what install added
# make package    build the release asset the updater downloads
#                 (dist/Tools-macos-<arch>.zip, dist\Tools-windows-<arch>.exe,
#                 dist/Tools-linux-<arch>.tar.gz)
# make dmg        macOS: dist/Tools-macos-<arch>.dmg, drag-to-Applications
# make installer  Windows: dist\Tools-Setup-windows-<arch>.exe (Inno Setup)
ifeq ($(OS),Windows_NT)
app:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Version $(VERSION) -Arch $(ARCH)

install:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Version $(VERSION) -Arch $(ARCH)

package:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Release -Version $(VERSION) -Arch $(ARCH)

installer:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Installer -Version $(VERSION) -Arch $(ARCH)

uninstall:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Uninstall
else ifeq ($(shell uname -s),Darwin)
GOGIO := $(shell go env GOPATH)/bin/gogio
INSTALL_DIR ?= /Applications
MAC_APP := $(DIST_DIR)/$(APP_NAME).app
PLIST := $(MAC_APP)/Contents/Info.plist

$(GOGIO):
	go install gioui.org/cmd/gogio@$(GIO_VERSION)

app: $(GOGIO)
	rm -rf "$(MAC_APP)"
	$(GOGIO) -target macos -arch $(ARCH) -appid $(APP_ID) -version $(APP_VERSION) -ldflags "$(VERSION_LDFLAGS)" -o "$(MAC_APP)" .
	@# gogio marks the bundle BNDL with no name; make it a proper application.
	plutil -replace CFBundlePackageType -string APPL "$(PLIST)"
	plutil -replace CFBundleName -string $(APP_NAME) "$(PLIST)"
	plutil -replace CFBundleDisplayName -string $(APP_NAME) "$(PLIST)"
	plutil -replace LSMinimumSystemVersion -string 11.0 "$(PLIST)"
	plutil -replace CFBundleShortVersionString -string "$(patsubst v%,%,$(VERSION))" "$(PLIST)"
	@# Re-sign ad hoc after editing Info.plist so macOS accepts the local build.
	codesign --force --deep --sign - "$(MAC_APP)"

install: app
	rm -rf "$(INSTALL_DIR)/$(APP_NAME).app"
	cp -R "$(MAC_APP)" "$(INSTALL_DIR)/"
	@echo "Installed $(INSTALL_DIR)/$(APP_NAME).app - open it from Launchpad, Spotlight or the Dock."

uninstall:
	rm -rf "$(INSTALL_DIR)/$(APP_NAME).app"

# Release asset the in-app updater downloads: dist/Tools-macos-<arch>.zip.
# ditto keeps the bundle's symlinks, permissions and signature intact.
package: app
	ditto -c -k --keepParent "$(MAC_APP)" "$(DIST_DIR)/$(APP_NAME)-macos-$(ARCH).zip"

# Disk image people download: opens a window with Tools and an Applications
# shortcut to drag it onto, like other Mac apps.
DMG_STAGE := $(DIST_DIR)/dmg
dmg: app
	rm -rf "$(DMG_STAGE)" "$(DIST_DIR)/$(APP_NAME)-macos-$(ARCH).dmg"
	mkdir -p "$(DMG_STAGE)"
	ditto "$(MAC_APP)" "$(DMG_STAGE)/$(APP_NAME).app"
	ln -s /Applications "$(DMG_STAGE)/Applications"
	hdiutil create -quiet -volname "$(APP_NAME)" -srcfolder "$(DMG_STAGE)" -ov -format UDZO "$(DIST_DIR)/$(APP_NAME)-macos-$(ARCH).dmg"
	rm -rf "$(DMG_STAGE)"

else
# Linux: a plain cgo build plus a menu entry and icon. Needs Gio's system
# libraries (see README, Install > Linux > From source).
LINUX_STAGE := $(DIST_DIR)/$(APP_NAME)
app:
	rm -rf "$(LINUX_STAGE)"
	mkdir -p "$(LINUX_STAGE)"
	go build -trimpath -ldflags="$(VERSION_LDFLAGS)" -o "$(LINUX_STAGE)/tools" .
	cp appicon.png "$(LINUX_STAGE)/tools.png"
	cp packaging/linux/tools.desktop packaging/linux/install.sh "$(LINUX_STAGE)/"
	chmod 755 "$(LINUX_STAGE)/install.sh"

install: app
	"$(LINUX_STAGE)/install.sh"

uninstall:
	packaging/linux/install.sh --uninstall

package: app
	tar -C "$(DIST_DIR)" -czf "$(DIST_DIR)/$(APP_NAME)-linux-$(ARCH).tar.gz" "$(APP_NAME)"
endif
