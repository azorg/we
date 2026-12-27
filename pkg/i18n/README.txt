package i18n // import "github.com/azorg/we/pkg/i18n"

Package i18n provides the RU/EN interface catalogs and locale detection (D-40,
REQ-UX-001). Code/error keys remain stable English identifiers; catalogs provide
localized user-facing text with English fallback.

FUNCTIONS

func Catalog(lang Lang) map[string]string
    Catalog returns a copy of the catalog for lang (English fallback).

func Keys() []string
    Keys returns sorted catalog keys.

func T(lang Lang, key string, args ...any) string
    T returns the localized string for key, formatting args when present.
    It falls back to English and then to the key itself.


TYPES

type Lang string
    Lang is an interface language code or the auto selector.

const (
	// Auto detects the language from WE_LANG/LC_ALL/LC_MESSAGES/LANG.
	Auto Lang = "auto"

	// RU is Russian.
	RU Lang = "ru"

	// EN is English.
	EN Lang = "en"
)
    Lang is an interface language code or the auto selector.

const DefaultLang Lang = EN
    DefaultLang is the fallback interface language.

func Normalize(raw string) Lang
    Normalize returns auto, ru or en for raw (unknown values map to auto).

func Resolve(setting string) Lang
    Resolve resolves the configured language (auto/ru/en) using WE_LANG and
    locale environment variables. Unknown/empty settings fall back to auto.

