package redactcfg // import "github.com/azorg/we/redact/config"

Package redactcfg maps the We Extend (we) redaction configuration into
pkg/redact Options. It is shared by we and redact so masking behavior and
defaults cannot diverge.

FUNCTIONS

func Options(cfg config.Config) redact.Options
    Options builds redaction engine options from configuration, including
    effective inline marker settings and replacement style. The helper is shared
    by we and redact so their masking behavior cannot diverge.

func OptionsForWorkspace(cfg config.Config, workDir string) redact.Options
    OptionsForWorkspace builds engine options for workDir, including the
    effective per-workspace redaction policy.

