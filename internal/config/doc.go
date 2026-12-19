// File: "doc.go"

// Package config implements We Extend zero-config configuration and auth.
//
// Defaults work without any config file. YAML is the default format and JSON
// is supported through yconf; the effective configuration follows the order
// flags > env > config file > defaults. API keys are stored separately in
// ~/.we/auth.yaml (or auth.json, 0600), never in config files or logs.
package config

// EOF: "doc.go"
