// Package buildinfo is the single source of truth for the application's
// identity and build metadata. Version, Commit and BuildTime are injected at
// build time via -ldflags; they fall back to "dev" values for local runs.
package buildinfo

const AppName = "SmartMeter"

var (
	// Version is the semantic version, set via:
	//   -ldflags "-X github.com/smartmeter/backend/internal/buildinfo.Version=1.2.3"
	Version = "0.1.0-dev"
	// Commit is the git SHA the binary was built from.
	Commit = "unknown"
	// BuildTime is the RFC3339 build timestamp.
	BuildTime = "unknown"
)

// Info is the serialisable view returned by the /version endpoint.
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time"`
}

// Current returns the build information for this binary.
func Current() Info {
	return Info{
		Name:      AppName,
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
	}
}
