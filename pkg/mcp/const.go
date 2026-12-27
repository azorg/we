// File: "const.go"

package mcp

// Immutable MCP protocol, limits and filesystem constants.
const (
	// protocolVersion is the MCP protocol revision advertised by clients.
	protocolVersion = "2024-11-05"

	// configAltYAMLFile and configJSONFile are alternate config filenames.
	configAltYAMLFile = "mcp.yml"
	configJSONFile    = "mcp.json"

	// projectDirName is the per-project configuration directory.
	projectDirName = ".we"

	// configDirPerm and configFilePerm are configuration file permissions.
	configDirPerm  = 0o700
	configFilePerm = 0o600

	// maxHTTPErrorDrainBytes bounds discarded error response bodies.
	maxHTTPErrorDrainBytes = 4096

	// maxHTTPBodyBytes bounds a non-streaming HTTP response body.
	maxHTTPBodyBytes = 8 << 20

	// maxOAuthBodyBytes bounds OAuth metadata/registration/token bodies.
	maxOAuthBodyBytes = 1 << 20

	// sseInitialBuffer and sseMaxBuffer bound SSE line scanning.
	sseInitialBuffer = 64 * 1024
	sseMaxBuffer     = 1024 * 1024

	// bufioReaderBytes is the buffered reader size for stdio streams.
	bufioReaderBytes = 64 * 1024

	// httpStatusMin and httpStatusMax delimit successful HTTP responses.
	httpStatusMin = 200
	httpStatusMax = 300

	// callbackPortMin and callbackPortMax bound the OAuth callback port.
	callbackPortMin = 1
	callbackPortMax = 65535

	// oauthVerifierBytes is the PKCE verifier entropy in bytes.
	oauthVerifierBytes = 32

	// oauthStateBytes is the OAuth state entropy in bytes.
	oauthStateBytes = 16
)

// EOF: "const.go"
