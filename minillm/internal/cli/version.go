// File: "version.go"

package cli

// versionString is the build version printed by `version` and sent as the
// User-Agent suffix. It is assigned by Main from the linker-provided value.
var versionString = "dev"

// setVersion records the linker build version for this process.
func setVersion(v string) {
	if v != "" {
		versionString = v
	}
}

// EOF: "version.go"
