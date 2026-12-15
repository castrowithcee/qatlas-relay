// Package version names the version of the running program.
package version

// Version is overridden at build time with
// -ldflags "-X github.com/castrowithcee/qatlas-relay/internal/version.Version=<v>".
var Version = "dev"
