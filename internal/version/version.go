// Package version holds build metadata injected at link time.
package version

// Version is overridden with -ldflags "-X .../internal/version.Version=1.0.0".
var Version = "dev"

// String returns the build version.
func String() string {
	return Version
}
