// File: "const.go"

package ext

// ToolFilterHook is reserved for synchronous authorization, not event delivery.
const ToolFilterHook = "tool_call_before"

// ResponsePresentedHook is emitted by the frontend after writing a final reply.
const ResponsePresentedHook = "response_presented"

// Immutable extension contract, filesystem and sandbox constants.
const (
	// maxSettingInteger is the largest safe integer in Lua's float64 representation.
	maxSettingInteger = 1<<53 - 1

	// volumeMigrated prevents a reset from resurrecting legacy beep state.
	volumeMigrated = "_volume_migrated"

	// ManifestFileName is the default extension manifest filename.
	ManifestFileName = "manifest.yaml"

	// manifestAltYAMLFile and manifestJSONFile are alternate manifest names.
	manifestAltYAMLFile = "manifest.yml"
	manifestJSONFile    = "manifest.json"

	// stateAltYAMLFile and stateJSONFile are alternate state filenames.
	stateAltYAMLFile = "extensions.yml"
	stateJSONFile    = "extensions.json"

	// extensionDirPerm and extensionFilePerm are scaffold permissions.
	extensionDirPerm  = 0o755
	extensionFilePerm = 0o644

	// stateDirPerm and stateFilePerm are state-store permissions.
	stateDirPerm  = 0o700
	stateFilePerm = 0o600

	// luaCallStackSize, luaRegistrySize, luaRegistryMaxSize and
	// luaRegistryGrowStep configure the restricted Lua state.
	luaCallStackSize    = 128
	luaRegistrySize     = 4096
	luaRegistryMaxSize  = 16384
	luaRegistryGrowStep = 1024

	// maxLuaDepth bounds recursive Lua<->Go value conversion.
	maxLuaDepth = 64

	// maxDecimalDigits fits a uint64 decimal representation.
	maxDecimalDigits = 20

	// maxPackEntryBytes and maxPackMetaBytes duplicate pack limits for the
	// archive reader where named defaults are not available.
	maxPackMetaBytes = 1 << 20
)

const (
	minLuaRecoveryDelayMS = 1
	maxLuaRecoveryDelayMS = 300_000
)

// EOF: "const.go"
