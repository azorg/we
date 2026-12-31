// File: "defaults.go"

package ext

import "time"

// Default extension runtime and manifest values.
const (
	// luaPipeGrace bounds waits for inherited output descriptors.
	luaPipeGrace = 250 * time.Millisecond

	// DefaultTimeout bounds each Lua call.
	DefaultTimeout = 5 * time.Second

	// DefaultIndexTimeout bounds one index provider operation (build, query or
	// status) when LuaOptions.IndexTimeout is unset.
	DefaultIndexTimeout = 2 * time.Hour

	// DefaultIndexAPITimeout caps one workspace or private database index API call.
	DefaultIndexAPITimeout = 2 * time.Minute

	// DefaultMaxScriptBytes limits Lua/process entry script size.
	DefaultMaxScriptBytes = 1 << 20

	// DefaultMaxResultBytes limits values returned by extensions.
	DefaultMaxResultBytes = 1 << 20

	// DefaultMaxLogMessageBytes, DefaultMaxLogFields and the field bounds limit
	// records sent through we.logger.
	DefaultMaxLogMessageBytes    = 4096
	DefaultMaxLogFields          = 32
	DefaultMaxLogFieldKeyBytes   = 64
	DefaultMaxLogFieldValueBytes = 1024

	// DefaultSessionStateKeyBytes and DefaultSessionStateValueBytes bound
	// branch-aware session state entries.
	DefaultSessionStateKeyBytes   = 128
	DefaultSessionStateValueBytes = 64 << 10

	// DefaultMaxLogs caps retained extension log lines.
	DefaultMaxLogs = 200

	// DefaultProcessTimeout bounds each process-runtime RPC call.
	DefaultProcessTimeout = 15 * time.Second

	// DefaultCloseTimeout bounds graceful runtime shutdown.
	DefaultCloseTimeout = 2 * time.Second

	// DefaultMaxPackEntryBytes caps one unpacked pack entry.
	DefaultMaxPackEntryBytes = 64 << 20

	// DefaultMaxPackMetaBytes caps pack metadata entries.
	DefaultMaxPackMetaBytes = 1 << 20

	// DefaultScannerInitialBytes and DefaultScannerMaxBytes bound line scanning.
	DefaultScannerInitialBytes = 64 * 1024
	DefaultScannerMaxBytes     = 1024 * 1024

	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultStateFileName is the default extension state filename.
	DefaultStateFileName = "extensions.yaml"
)

// EOF: "defaults.go"
