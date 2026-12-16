// Package version reports which release of tools is running.
//
// Release builds stamp the git tag in at link time:
//
//	go build -ldflags "-X github.com/farreljordan/tools/internal/version.Version=v1.2.0"
//
// make app/install and scripts/install-windows.ps1 do this from the tag on
// HEAD. Anything else (go run, an untagged commit) reports "dev", and dev
// builds never offer updates.
package version

import (
	"runtime/debug"

	"golang.org/x/mod/semver"
)

// Version is set with -ldflags -X. Keep it a plain string var for that.
var Version = "dev"

// Current returns the running version: the stamped tag, else the module
// version recorded by `go install ...@vX.Y.Z`, else "dev".
func Current() string {
	if semver.IsValid(Version) {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; semver.IsValid(v) && semver.Prerelease(v) == "" {
			return v
		}
	}
	return "dev"
}

// IsRelease reports whether this build came from a version tag, which is
// what update checks compare against.
func IsRelease() bool { return semver.IsValid(Current()) }
