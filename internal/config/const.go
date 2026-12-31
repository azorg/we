// File: "const.go"

package config

import "time"

// Immutable configuration contract constants: validation bounds, format
// names, file permissions and parser thresholds.
const (
	// MinScrollLines is the minimum transcript scroll step.
	MinScrollLines = 1

	// MaxScrollLines is the maximum transcript scroll step.
	MaxScrollLines = 8

	// MinTpsWindowSeconds is the minimum Working tokens/sec window.
	MinTpsWindowSeconds = 1

	// MaxTpsWindowSeconds is the maximum Working tokens/sec window.
	MaxTpsWindowSeconds = 60

	// MinUIStatusTimeoutSeconds is the minimum extension status timeout (0 disables auto-hide).
	MinUIStatusTimeoutSeconds = 0

	// MaxUIStatusTimeoutSeconds is the maximum extension status timeout.
	MaxUIStatusTimeoutSeconds = 3600

	// MinIndexQuotaMB is the minimum per-provider index database quota in MiB.
	MinIndexQuotaMB = 1

	// MaxIndexQuotaMB is the maximum per-provider index database quota in MiB.
	MaxIndexQuotaMB = 8192

	// MaxIndexProviderList caps the index.priority and index.disabled entries.
	MaxIndexProviderList = 64

	// MinSubagentMaxDepth is the minimum nested subagent depth.
	MinSubagentMaxDepth = 1

	// MinEditorPaddingX is the minimum horizontal editor padding.
	MinEditorPaddingX = 0

	// MaxEditorPaddingX is the maximum horizontal editor padding.
	MaxEditorPaddingX = 3

	// MinAutocompleteMaxVisible is the minimum visible autocomplete item count.
	MinAutocompleteMaxVisible = 3

	// MaxAutocompleteMaxVisible is the maximum visible autocomplete item count.
	MaxAutocompleteMaxVisible = 20

	// MaxFullscreenWheelScrollLines is the maximum fullscreen wheel scroll step.
	MaxFullscreenWheelScrollLines = 100

	// MinPositiveLimit is the minimum value for positive resource limits.
	MinPositiveLimit = 1

	// MinOutputLines is the minimum output head preview line count.
	MinOutputLines = 1

	// MaxOutputLines is the maximum output head preview line count.
	MaxOutputLines = 100

	// ConfigFileName is the default YAML configuration file name.
	ConfigFileName = "config.yaml"

	// ConfigAltYAMLName is the alternate YAML configuration file name.
	ConfigAltYAMLName = "config.yml"

	// ConfigJSONName is the JSON configuration file name.
	ConfigJSONName = "config.json"

	// ModelsFileName is the default YAML models file name.
	ModelsFileName = "models.yaml"

	// ModelsAltYAMLName is the alternate YAML models file name.
	ModelsAltYAMLName = "models.yml"

	// ModelsJSONName is the JSON models file name.
	ModelsJSONName = "models.json"

	// YAMLIndent is the generated YAML indentation width.
	YAMLIndent = 2

	// MaxCurrencyLen caps an explicit currency code.
	MaxCurrencyLen = 16

	// TokenKiloMultiplier converts a K suffix.
	TokenKiloMultiplier = 1000.0

	// TokenMillionMultiplier converts an M suffix.
	TokenMillionMultiplier = 1000000.0

	// ProbeTimeout bounds the setup-wizard connectivity probe.
	ProbeTimeout = 800 * time.Millisecond

	// ProbeServerErrorMin is the first HTTP status treated as a server error.
	ProbeServerErrorMin = 500

	// ConfigFilePerm is the default mode for rewritten config files.
	ConfigFilePerm = 0o640

	// AgentDirPerm is the mode for agent and configuration directories.
	AgentDirPerm = 0o700

	// ConfigDirPerm is the mode for config parent directories created by CLI init.
	ConfigDirPerm = 0o750

	// SecretFilePerm is the mode for files containing credentials.
	SecretFilePerm = 0o600

	// WizardMaskedSecret replaces an entered secret in wizard echo lines.
	WizardMaskedSecret = "********"
)

// EOF: "const.go"
