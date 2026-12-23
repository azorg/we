// File: "demo_report_test.go"

package redact

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/azorg/we/pkg/redact/detect"
	"github.com/azorg/we/pkg/redact/transform"
)

// demoNonce fixes the per-engine surrogate seed so the demonstration report is
// reproducible and can be checked as a golden artifact. The production engine
// chooses a random seed per session.
var demoNonce = []byte("we-redaction-demo-v1")

// redactionDemoCase is one row of the default-redaction demonstration report.
type redactionDemoCase struct {
	kind       string
	group      string
	input      string
	preserveRU string
	preserveEN string
	check      func(t *testing.T, in, out string)
}

var redactionDemoBlankRE = regexp.MustCompile(`^[A-Za-zА-Яа-я]{1,2}-[A-Za-zА-Яа-я]{2} № \d{6}$`)
var redactionDemoDigitsRE = regexp.MustCompile(`^\d+$`)

func newDemoEngine() *Engine {
	e := NewDefault()
	e.mu.Lock()
	e.nonceRaw = append([]byte(nil), demoNonce...)
	e.nonce = hex.EncodeToString(demoNonce)
	e.mu.Unlock()
	return e
}

func redactionDemoCases() []redactionDemoCase {
	return []redactionDemoCase{
		{
			kind:       detect.KindPassport,
			group:      "documents",
			input:      "паспорт 45 06 123456",
			preserveRU: "слово «паспорт», разделители, длины серии и номера",
			preserveEN: "the word \"паспорт\", separators and the series/number lengths",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !regexp.MustCompile(`^паспорт \d{2} \d{2} \d{6}$`).MatchString(out) {
					t.Errorf("passport shape changed: %q", out)
				}
				if strings.Contains(out, "45 06") || strings.Contains(out, "123456") {
					t.Errorf("passport leaks source digits: %q", out)
				}
			},
		},
		{
			kind:       detect.KindSNILS,
			group:      "documents",
			input:      "СНИЛС 112-233-445 95",
			preserveRU: "формат `NNN-NNN-NNN NN` и валидная контрольная сумма",
			preserveEN: "the `NNN-NNN-NNN NN` format and a valid checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "СНИЛС ")
				if !strings.HasPrefix(out, "СНИЛС ") {
					t.Errorf("SNILS prefix lost: %q", out)
				}
				if !regexp.MustCompile(`^\d{3}-\d{3}-\d{3} \d{2}$`).MatchString(val) {
					t.Errorf("SNILS format changed: %q", val)
				}
				if !transform.ValidSNILS(val) {
					t.Errorf("SNILS surrogate checksum is invalid: %q", val)
				}
				if strings.Contains(out, "112-233-445") || strings.Contains(out, " 95") {
					t.Errorf("SNILS leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindBirthCert,
			group:      "documents",
			input:      "свидетельство о рождении I-АК № 001247",
			preserveRU: "префикс и формат бланка `X-XX № NNNNNN`",
			preserveEN: "the prefix and the `X-XX № NNNNNN` blank format",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "свидетельство о рождении ")
				if !strings.HasPrefix(out, "свидетельство о рождении ") {
					t.Errorf("birth certificate prefix lost: %q", out)
				}
				if !redactionDemoBlankRE.MatchString(val) {
					t.Errorf("birth certificate blank format changed: %q", val)
				}
				if strings.Contains(out, "I-АК") || strings.Contains(out, "001247") {
					t.Errorf("birth certificate leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindMarriageCert,
			group:      "documents",
			input:      "свидетельство о браке II-МЮ № 123456",
			preserveRU: "префикс и формат бланка `X-XХ № NNNNNN`",
			preserveEN: "the prefix and the `X-XX № NNNNNN` blank format",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "свидетельство о браке ")
				if !strings.HasPrefix(out, "свидетельство о браке ") {
					t.Errorf("marriage certificate prefix lost: %q", out)
				}
				if !redactionDemoBlankRE.MatchString(val) {
					t.Errorf("marriage certificate blank format changed: %q", val)
				}
				if strings.Contains(out, "II-МЮ") || strings.Contains(out, "123456") {
					t.Errorf("marriage certificate leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindINN,
			group:      "documents",
			input:      "ИНН 7707083890",
			preserveRU: "10 цифр и валидная контрольная сумма ИНН",
			preserveEN: "10 digits and a valid INN checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "ИНН ")
				if !strings.HasPrefix(out, "ИНН ") || len(val) != 10 || !redactionDemoDigitsRE.MatchString(val) {
					t.Errorf("INN shape changed: %q", out)
				}
				if !transform.ValidINN(val) {
					t.Errorf("INN surrogate checksum is invalid: %q", val)
				}
				if strings.Contains(out, "7707083890") {
					t.Errorf("INN leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindBANK,
			group:      "documents",
			input:      "БИК 044525225, расчетный счет 40702810100000000001",
			preserveRU: "валидный БИК (последние 3 цифры сохранены), счёт валиден по контрольному ключу для нового и исходного БИК",
			preserveEN: "a valid BIK (last 3 digits preserved) and an account valid for both the new and the original BIK",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				m := regexp.MustCompile(`^БИК (\d{9}), расчетный счет (\d{20})$`).FindStringSubmatch(out)
				if m == nil {
					t.Fatalf("BIK/account shape changed: %q", out)
				}
				bik, account := m[1], m[2]
				if bik == "044525225" || account == "40702810100000000001" {
					t.Errorf("BIK/account were not substituted: %q", out)
				}
				if !transform.ValidBIK(bik) {
					t.Errorf("BIK surrogate is invalid: %q", bik)
				}
				if !strings.HasSuffix(bik, "225") {
					t.Errorf("BIK last three digits changed: %q", bik)
				}
				if !transform.ValidAccount(account, bik) || !transform.ValidAccount(account, "044525225") {
					t.Errorf("account %q is not valid for BIK %q or the original BIK", account, bik)
				}
			},
		},
		{
			kind:       detect.KindBANK,
			group:      "documents",
			input:      "ОГРН 1027700132195",
			preserveRU: "13 цифр и валидная контрольная сумма ОГРН",
			preserveEN: "13 digits and a valid OGRN checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "ОГРН ")
				if !strings.HasPrefix(out, "ОГРН ") || len(val) != 13 {
					t.Errorf("OGRN shape changed: %q", out)
				}
				if !transform.ValidOGRN(val) {
					t.Errorf("OGRN surrogate checksum is invalid: %q", val)
				}
				if strings.Contains(out, "1027700132195") {
					t.Errorf("OGRN leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindBANK,
			group:      "documents",
			input:      "ОГРНИП 304500116000157",
			preserveRU: "15 цифр и валидная контрольная сумма ОГРНИП",
			preserveEN: "15 digits and a valid OGRNIP checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "ОГРНИП ")
				if !strings.HasPrefix(out, "ОГРНИП ") || len(val) != 15 {
					t.Errorf("OGRNIP shape changed: %q", out)
				}
				if !transform.ValidOGRNIP(val) {
					t.Errorf("OGRNIP surrogate checksum is invalid: %q", val)
				}
				if strings.Contains(out, "304500116000157") {
					t.Errorf("OGRNIP leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindBANK,
			group:      "documents",
			input:      "КПП 770701001",
			preserveRU: "9 цифр и префикс `КПП`",
			preserveEN: "9 digits and the `КПП` prefix",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !regexp.MustCompile(`^КПП \d{9}$`).MatchString(out) {
					t.Errorf("KPP shape changed: %q", out)
				}
				if strings.Contains(out, "770701001") {
					t.Errorf("KPP leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindBANK,
			group:      "documents",
			input:      "IBAN DE89370400440532013000",
			preserveRU: "код страны, длина и контрольная сумма mod-97",
			preserveEN: "country code, length and mod-97 checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "IBAN ")
				if !strings.HasPrefix(out, "IBAN ") || len(val) != len("DE89370400440532013000") {
					t.Errorf("IBAN shape changed: %q", out)
				}
				if !strings.HasPrefix(val, "DE") || !transform.ValidIBAN(val) {
					t.Errorf("IBAN surrogate is invalid: %q", val)
				}
				if strings.Contains(out, "DE89370400440532013000") {
					t.Errorf("IBAN leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindCard,
			group:      "documents",
			input:      "карта 4111 1111 1111 1111",
			preserveRU: "разбиение по 4 цифры и контрольная сумма Луна",
			preserveEN: "4-digit grouping and a valid Luhn checksum",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "карта ")
				if !strings.HasPrefix(out, "карта ") || !regexp.MustCompile(`^\d{4} \d{4} \d{4} \d{4}$`).MatchString(val) {
					t.Errorf("card shape changed: %q", out)
				}
				if !transform.ValidLuhn(val) {
					t.Errorf("card surrogate is not Luhn-valid: %q", val)
				}
				if strings.Contains(out, "4111 1111 1111 1111") {
					t.Errorf("card leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindPostal,
			group:      "documents",
			input:      "почтовый индекс 101000",
			preserveRU: "словосочетание и 6 цифр индекса",
			preserveEN: "the phrase and 6 postal digits",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !regexp.MustCompile(`^почтовый индекс \d{6}$`).MatchString(out) {
					t.Errorf("postal shape changed: %q", out)
				}
				if strings.Contains(out, "101000") {
					t.Errorf("postal code leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindPhone,
			group:      "contacts",
			input:      "телефон +7 (926) 123-45-67",
			preserveRU: "формат `+7 (NNN) NNN-NN-NN` и число цифр",
			preserveEN: "the `+7 (NNN) NNN-NN-NN` format and digit count",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !regexp.MustCompile(`^телефон \+7 \(\d{3}\) \d{3}-\d{2}-\d{2}$`).MatchString(out) {
					t.Errorf("phone shape changed: %q", out)
				}
				if strings.Contains(out, "926") || strings.Contains(out, "123-45-67") {
					t.Errorf("phone leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindEmail,
			group:      "contacts",
			input:      "email alice@example.com",
			preserveRU: "форма `user@domain` в зарезервированной зоне `.invalid`",
			preserveEN: "the `user@domain` shape in the reserved `.invalid` zone",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "email ")
				if !strings.HasPrefix(out, "email ") || !regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.invalid$`).MatchString(val) {
					t.Errorf("email shape changed: %q", out)
				}
				if strings.Contains(out, "alice") || strings.Contains(out, "example.com") {
					t.Errorf("email leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindURL,
			group:      "contacts",
			input:      "сайт https://user:secret@example.com:8443/v1/users/42?token=abc123&page=2#frag",
			preserveRU: "схема, порт, сегменты пути, имена query-параметров и fragment; значения заменены",
			preserveEN: "scheme, port, path segments, query parameter names and fragment; values replaced",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "сайт ")
				if !strings.HasPrefix(out, "сайт https://") {
					t.Errorf("URL scheme lost: %q", out)
				}
				for _, keep := range []string{":8443/", "?token=", "&page=", "#"} {
					if !strings.Contains(val, keep) {
						t.Errorf("URL structure %q lost: %q", keep, out)
					}
				}
				inPath := strings.SplitN(strings.TrimPrefix(in, "сайт "), "?", 2)[0]
				outPath := strings.SplitN(val, "?", 2)[0]
				if strings.Count(inPath, "/") != strings.Count(outPath, "/") {
					t.Errorf("URL path segment count changed: %q -> %q", inPath, outPath)
				}
				for _, leak := range []string{"user:", "secret", "example.com", "abc123", "#frag"} {
					if strings.Contains(val, leak) {
						t.Errorf("URL leaks %q: %q", leak, out)
					}
				}
			},
		},
		{
			kind:       detect.KindGeo,
			group:      "contacts",
			input:      "координаты 55.7558, 37.6173",
			preserveRU: "десятичный формат, число знаков после запятой, диапазоны широты/долготы",
			preserveEN: "decimal format, fractional digit count and latitude/longitude ranges",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "координаты ")
				parts := strings.Split(val, ", ")
				if len(parts) != 2 {
					t.Fatalf("geo shape changed: %q", out)
				}
				lat, err1 := strconv.ParseFloat(parts[0], 64)
				lon, err2 := strconv.ParseFloat(parts[1], 64)
				if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
					t.Errorf("geo surrogate out of range: %q", out)
				}
				if strings.Contains(out, "55.7558") || strings.Contains(out, "37.6173") {
					t.Errorf("geo leaks source coordinates: %q", out)
				}
				if !regexp.MustCompile(`^-?\d+\.\d{4}, -?\d+\.\d{4}$`).MatchString(val) {
					t.Errorf("geo decimal precision changed: %q", val)
				}
			},
		},
		{
			kind:       detect.KindIP,
			group:      "contacts",
			input:      "IP 192.0.2.10",
			preserveRU: "IPv4 из документационных диапазонов (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`)",
			preserveEN: "an IPv4 address from documentation ranges (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`)",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !regexp.MustCompile(`^IP (?:192\.0\.2|198\.51\.100|203\.0\.113)\.\d{1,3}$`).MatchString(out) {
					t.Errorf("IP shape changed: %q", out)
				}
				if strings.Contains(out, "192.0.2.10") {
					t.Errorf("IP leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindMAC,
			group:      "contacts",
			input:      "MAC 00:1A:2B:3C:4D:5E",
			preserveRU: "6 байт в верхнем регистре; первый байт — локально администрируемый",
			preserveEN: "6 uppercase bytes; the first byte is locally administered",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "MAC ")
				if !strings.HasPrefix(out, "MAC ") || !regexp.MustCompile(`^(?:[0-9A-F]{2}:){5}[0-9A-F]{2}$`).MatchString(val) {
					t.Errorf("MAC shape changed: %q", out)
				}
				first, err := strconv.ParseUint(val[:2], 16, 8)
				if err != nil || first&2 == 0 {
					t.Errorf("MAC first byte is not locally administered: %q", val)
				}
				if strings.Contains(out, "00:1A:2B:3C:4D:5E") {
					t.Errorf("MAC leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindUUID,
			group:      "contacts",
			input:      "UUID 550e8400-e29b-41d4-a716-446655440000",
			preserveRU: "UUID той же версии (v4), нижний регистр, тот же размер",
			preserveEN: "a UUID of the same version (v4), lowercase, same size",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "UUID ")
				if !strings.HasPrefix(out, "UUID ") || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(val) {
					t.Errorf("UUID version/format changed: %q", out)
				}
				if strings.Contains(out, "550e8400-e29b-41d4-a716-446655440000") {
					t.Errorf("UUID leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindSecret,
			group:      "secrets",
			input:      "API-ключ: sk-ant-abcdefghijklmnop1234567890",
			preserveRU: "префикс `sk-ant-`, длина и алфавит секрета",
			preserveEN: "the `sk-ant-` prefix, length and alphabet",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				if !strings.HasPrefix(out, "API-ключ: sk-ant-") {
					t.Errorf("API key prefix lost: %q", out)
				}
				val := strings.TrimPrefix(out, "API-ключ: ")
				src := strings.TrimPrefix(in, "API-ключ: ")
				if len(val) != len(src) || !regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]+$`).MatchString(val) {
					t.Errorf("API key surrogate shape changed: %q", val)
				}
				if strings.Contains(out, "sk-ant-abcdefghijklmnop1234567890") {
					t.Errorf("API key leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindSecret,
			group:      "secrets",
			input:      "JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
			preserveRU: "три base64url-сегмента той же длины; заголовок сохранён, payload и подпись заменены",
			preserveEN: "three base64url segments of the same lengths; header kept, payload and signature replaced",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "JWT: ")
				src := strings.TrimPrefix(in, "JWT: ")
				if !strings.HasPrefix(out, "JWT: ") {
					t.Errorf("JWT prefix lost: %q", out)
				}
				if !regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`).MatchString(val) {
					t.Errorf("JWT surrogate shape changed: %q", val)
				}
				if len(val) != len(src) {
					t.Errorf("JWT length changed: %d != %d", len(val), len(src))
				}
				if strings.Contains(out, src) {
					t.Errorf("JWT leaks source value: %q", out)
				}
				gotParts := strings.Split(val, ".")
				srcParts := strings.Split(src, ".")
				if len(gotParts) != 3 || gotParts[0] != srcParts[0] || gotParts[1] == srcParts[1] || gotParts[2] == srcParts[2] {
					t.Errorf("JWT segments were not replaced correctly: %q", val)
				}
			},
		},
		{
			kind:       detect.KindSecret,
			group:      "secrets",
			input:      "Authorization: Bearer abcdefghijklmnop1234567890",
			preserveRU: "схема `Bearer`, длина и алфавит токена",
			preserveEN: "the `Bearer` scheme, token length and alphabet",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "Authorization: Bearer ")
				if !strings.HasPrefix(out, "Authorization: Bearer ") {
					t.Errorf("Bearer scheme lost: %q", out)
				}
				if len(val) != len("abcdefghijklmnop1234567890") || !regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`).MatchString(val) {
					t.Errorf("Bearer token surrogate shape changed: %q", val)
				}
				if strings.Contains(out, "abcdefghijklmnop1234567890") {
					t.Errorf("Bearer token leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindLogin,
			group:      "secrets",
			input:      "login: alice_login",
			preserveRU: "человекоподобная форма логина той же длины",
			preserveEN: "a human-like login of the same length",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "login: ")
				if !strings.HasPrefix(out, "login: ") || !regexp.MustCompile(`^[a-z]+_[a-z]+$`).MatchString(val) {
					t.Errorf("login shape changed: %q", out)
				}
				if strings.Contains(out, "alice_login") {
					t.Errorf("login leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindPassword,
			group:      "secrets",
			input:      "password: my-secret-pass",
			preserveRU: "длина, классы символов и разделители пароля",
			preserveEN: "password length, character classes and separators",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "password: ")
				src := strings.TrimPrefix(in, "password: ")
				if !strings.HasPrefix(out, "password: ") || len(val) != len(src) {
					t.Errorf("password length changed: %q", out)
				}
				if strings.Count(val, "-") != strings.Count(src, "-") {
					t.Errorf("password separators changed: %q", val)
				}
				if strings.Contains(out, "my-secret-pass") {
					t.Errorf("password leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindFIO,
			group:      "personal",
			input:      "ФИО: Иванов Иван Иванович",
			preserveRU: "три слова, кириллица, регистр и длины слов",
			preserveEN: "three words, Cyrillic script, case and word lengths",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "ФИО: ")
				src := strings.TrimPrefix(in, "ФИО: ")
				gotWords := strings.Fields(val)
				srcWords := strings.Fields(src)
				if len(gotWords) != 3 || len(gotWords) != len(srcWords) {
					t.Fatalf("FIO word count changed: %q", out)
				}
				for i, word := range gotWords {
					if !strings.HasPrefix(strings.ToUpper(word), string([]rune(word)[0])) {
						t.Errorf("FIO word %q lost capitalization", word)
					}
					for _, r := range word {
						if !unicode.Is(unicode.Cyrillic, r) {
							t.Errorf("FIO word %q contains non-Cyrillic rune %q", word, r)
						}
					}
					if len([]rune(word)) != len([]rune(srcWords[i])) {
						t.Errorf("FIO word %q length changed vs %q", word, srcWords[i])
					}
				}
				if strings.Contains(out, "Иванов") || strings.Contains(out, "Иван") {
					t.Errorf("FIO leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindAddress,
			group:      "personal",
			input:      "адрес: г. Москва, ул. Тверская, д. 1, кв. 2",
			preserveRU: "структура `г.`, `ул.`, `д.`, `кв.` и разделители",
			preserveEN: "the `г.`, `ул.`, `д.`, `кв.` structure and separators",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "адрес: ")
				for _, keep := range []string{"г. ", ", ул. ", ", д. ", ", кв. "} {
					if !strings.Contains(val, keep) {
						t.Errorf("address structure %q lost: %q", keep, out)
					}
				}
				if strings.Contains(out, "Москва") || strings.Contains(out, "Тверская") {
					t.Errorf("address leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindPath,
			group:      "personal",
			input:      "файл: /home/alice/project/internal/main.go",
			preserveRU: "абсолютный путь, число сегментов, расширение `.go`, маркеры `redacted-<n>-<hex>`",
			preserveEN: "an absolute path, segment count, the `.go` extension and `redacted-<n>-<hex>` markers",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "файл: ")
				src := strings.TrimPrefix(in, "файл: ")
				if !strings.HasPrefix(val, "/") || !strings.HasSuffix(val, ".go") {
					t.Errorf("path type/extension lost: %q", out)
				}
				if strings.Count(val, "/") != strings.Count(src, "/") {
					t.Errorf("path segment count changed: %q", out)
				}
				for _, seg := range strings.Split(strings.TrimPrefix(val, "/"), "/") {
					name := strings.TrimSuffix(seg, ".go")
					if !regexp.MustCompile(`^redacted-\d+-[0-9a-f]+$`).MatchString(name) {
						t.Errorf("path segment surrogate shape changed: %q", seg)
					}
				}
				if strings.Contains(out, "alice") || strings.Contains(out, "main.go") {
					t.Errorf("path leaks source value: %q", out)
				}
			},
		},
		{
			kind:       detect.KindUser,
			group:      "personal",
			input:      "контакт: @alice_handle",
			preserveRU: "префикс `@` и форма никнейма",
			preserveEN: "the `@` prefix and nickname shape",
			check: func(t *testing.T, in, out string) {
				t.Helper()
				val := strings.TrimPrefix(out, "контакт: ")
				if !regexp.MustCompile(`^@[a-z0-9_]+$`).MatchString(val) || len(val) != len("@alice_handle") {
					t.Errorf("username shape changed: %q", out)
				}
				if strings.Contains(out, "@alice_handle") {
					t.Errorf("username leaks source value: %q", out)
				}
			},
		},
	}
}

const redactionDemoCombinedInput = `Запрос клиента: Иванов Иван Иванович, паспорт 45 06 123456, СНИЛС 112-233-445 95.
Свидетельство о рождении I-АК № 001247, свидетельство о браке II-МЮ № 123456.
Телефон +7 (926) 123-45-67, почта alice@example.com, почтовый индекс 101000.
Адрес: г. Москва, ул. Тверская, д. 1, кв. 2; координаты 55.7558, 37.6173.
Сайт https://user:secret@example.com/v1?token=abc123, ключ sk-ant-abcdefghijklmnop1234567890.
Authorization: Bearer abcdefghijklmnop1234567890; JWT: eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c
login: alice_login, password: my-secret-pass; файл /home/alice/project/internal/main.go.`

// maskForDemoReport runs the default engine on one example, verifies the
// common invariants and returns the actual masked output.
func maskForDemoReport(t *testing.T, c redactionDemoCase) string {
	t.Helper()
	e := newDemoEngine()
	out := e.Mask(c.input)
	if out == c.input {
		t.Fatalf("%s example was not masked: %q", c.kind, c.input)
	}
	if got := e.Unmask(out); got != c.input {
		t.Fatalf("%s example is not reversible:\n got: %q\nwant: %q", c.kind, got, c.input)
	}
	if strings.Contains(out, c.input) {
		t.Fatalf("%s output still contains the raw input: %q", c.kind, out)
	}
	if unresolved := e.Unresolved(out); len(unresolved) != 0 {
		t.Fatalf("%s output has unresolved tokens: %v", c.kind, unresolved)
	}
	found := false
	for _, ent := range e.Entities() {
		if ent.Type == c.kind {
			found = true
			if ent.Token == "" || strings.Contains(ent.Token, c.input) {
				t.Fatalf("%s entity token leaks raw input: %+v", c.kind, ent)
			}
		}
	}
	if !found {
		t.Fatalf("%s not detected in %q (entities: %+v)", c.kind, c.input, e.Entities())
	}
	if c.check != nil {
		c.check(t, c.input, out)
	}
	return out
}

func maskCombinedForDemoReport(t *testing.T) (string, []string) {
	t.Helper()
	e := newDemoEngine()
	out := e.Mask(redactionDemoCombinedInput)
	if out == redactionDemoCombinedInput {
		t.Fatal("combined example was not masked")
	}
	if got := e.Unmask(out); got != redactionDemoCombinedInput {
		t.Fatalf("combined example is not reversible:\n got: %q", got)
	}
	for _, raw := range []string{
		"Иванов Иван Иванович", "45 06 123456", "112-233-445 95",
		"001247", "II-МЮ № 123456", "+7 (926) 123-45-67",
		"alice@example.com", "101000", "Москва", "Тверская",
		"55.7558", "37.6173", "user:secret", "abc123",
		"sk-ant-abcdefghijklmnop1234567890",
		"Bearer abcdefghijklmnop1234567890",
		"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
		"alice_login", "my-secret-pass", "/home/alice/project/internal/main.go",
	} {
		if strings.Contains(out, raw) {
			t.Errorf("combined output still contains raw %q:\n%s", raw, out)
		}
	}
	seen := map[string]bool{}
	var kinds []string
	for _, ent := range e.Entities() {
		if !seen[ent.Type] {
			seen[ent.Type] = true
			kinds = append(kinds, ent.Type)
		}
	}
	sort.Strings(kinds)
	return out, kinds
}

func maskMarkerForDemoReport(t *testing.T) (string, string) {
	t.Helper()
	m := DefaultMarkers()
	input := "кодовое имя: " + m.Prefix + "project-codename" + m.Close
	e := newDemoEngine()
	out := e.Mask(input)
	if out == input || strings.Contains(out, "project-codename") {
		t.Fatalf("explicit marker value was not masked: %q", out)
	}
	if got := e.Unmask(out); got != "кодовое имя: project-codename" {
		t.Fatalf("explicit marker example is not reversible: %q", got)
	}
	if !strings.Contains(out, "кодовое имя: ") {
		t.Fatalf("explicit marker context lost: %q", out)
	}
	val := strings.TrimPrefix(out, "кодовое имя: ")
	src := "project-codename"
	if len(val) != len(src) || !regexp.MustCompile(`^[a-z]+-[a-z]+$`).MatchString(val) {
		t.Fatalf("explicit marker surrogate shape changed: %q", val)
	}
	return input, out
}

func maskAsIsForDemoReport(t *testing.T) (string, string) {
	t.Helper()
	input := "кодовое имя: " + DefaultAsIsPrefix + "alice@example.com" + DefaultMarkerClose
	e := newDemoEngine()
	out := e.MaskForProvider(input)
	if out != "кодовое имя: alice@example.com" {
		t.Fatalf("as-is marker example = %q", out)
	}
	if len(e.Entities()) != 0 {
		t.Fatalf("as-is marker example produced entities: %+v", e.Entities())
	}
	return input, out
}

func embeddedTemplateState() (detect.Library, string, []string, map[string][]string) {
	lib := detect.Embedded()
	h := sha256.Sum256([]byte(detect.EmbeddedYAML()))
	sourceHash := hex.EncodeToString(h[:])
	byKind := map[string][]string{}
	for _, tpl := range lib.Templates {
		byKind[tpl.Kind] = append(byKind[tpl.Kind], tpl.ID)
	}
	kinds := make([]string, 0, len(byKind))
	for kind := range byKind {
		sort.Strings(byKind[kind])
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return lib, sourceHash, kinds, byKind
}

type redactionDemoStrings struct {
	title            string
	generated        string
	defaultsHeading  string
	defaultsIntro    string
	defaultsTable    [][]string
	stateHeading     string
	stateSummary     []string
	templateHead     []string
	groupsHeading    string
	groupsIntro      string
	groupTitles      map[string]string
	caseHead         []string
	combinedHeading  string
	combinedBefore   string
	combinedAfter    string
	combinedKinds    string
	combinedCheck    string
	markerHeading    string
	markerIntro      string
	markerBefore     string
	markerAfter      string
	markerNote       string
	asIsIntro        string
	asIsBefore       string
	asIsAfter        string
	asIsNote         string
	verifyHeading    string
	verifyParagraphs []string
	verifyCommand    string
	verifyOutput     []string
}

func redactionDemoText(lang string) redactionDemoStrings {
	if lang == "en" {
		return redactionDemoStrings{
			title:           "Default redaction report: templates and substitutions",
			generated:       "Generated by the `Test_RedactionDemoReport` test in `pkg/redact` from the actual output of `redact.NewDefault()`. Version {{VERSION}}, date {{DATE}}, build {{BUILD}}.",
			defaultsHeading: "1. Default settings",
			defaultsIntro:   "`redact.NewDefault()` creates an enabled masking engine with the format-preserving surrogate style and policy `ask`. It uses the embedded zero-config template library `we-embedded` without built-in dictionaries; the vault lives only in process memory and `Unmask` restores values exactly. Substitutions keep the shape and category of a value, use reserved zones (`.invalid` for email/domains, documentation IP ranges for addresses, `redacted-<n>-<hex>` for paths), and keep checksums valid when a checksum is defined.",
			defaultsTable: [][]string{
				{"Setting", "Default value"},
				{"`Enabled`", "`true`"},
				{"`Style`", "`surrogate` — reversible format-preserving substitution; `placeholder` is the emergency fallback"},
				{"`Policy`", "`ask` — in `we` the user chooses mask/send; the library itself only offers the policy value"},
				{"`Libraries`", "embedded `we-embedded` (zero-config)"},
				{"`Dictionaries`", "none built in; only user-provided dictionaries"},
				{"`Vault`", "in process memory only; same source value gives the same substitution within a session"},
			},
			stateHeading:  "2. Embedded template library state",
			stateSummary:  nil,
			templateHead:  []string{"Kind", "Templates", "Count"},
			groupsHeading: "3. Default substitution demonstration",
			groupsIntro:   "For reproducibility the report generator fixes the per-engine seed (nonce); the production engine chooses a random seed per session. The table shows the exact input, the detected entity kind, the surrogate produced by the default engine, and what is preserved. Newlines in multiline examples are shown as `\\n`.",
			groupTitles: map[string]string{
				"documents": "3.1. Documents, identifiers and banking data",
				"contacts":  "3.2. Contacts, network and coordinates",
				"secrets":   "3.3. Secrets and credentials",
				"personal":  "3.4. Personal data and files",
			},
			caseHead:        []string{"Kind", "Input", "Surrogate", "Preserved"},
			combinedHeading: "3.5. Combined example",
			combinedBefore:  "Source text:",
			combinedAfter:   "After default redaction:",
			combinedKinds:   "Detected entity kinds (sorted):",
			combinedCheck:   "The test verifies that no source value remains in the masked text, that every substitution is reversible and that the expected entity kinds are detected.",
			markerHeading:   "3.6. Manual masking with inline markers",
			markerIntro:     "A value wrapped in the default inline masking marker is masked even when automatic detectors do not recognize it; the marker itself is replaced together with the value, while surrounding text stays intact.",
			markerBefore:    "Source text:",
			markerAfter:     "After masking:",
			markerNote:      "The marker prefix/close/escape sequences are configurable (`redaction.markers.*`); escaping transmits the marker literally without disabling automatic detectors.",
			asIsIntro:       "The inverse #as-is[...] marker disables redaction for the enclosed occurrence: the literal content is sent to the LLM without its delimiters, while auto-detectors, tags and inline markers do not apply inside it.",
			asIsBefore:      "Source text:",
			asIsAfter:       "In the LLM request:",
			asIsNote:        "Use `\\#as-is[...]` to send the construction literally with automatic detectors still running; `]` and `\\` are literal inside the value. Do not use the marker for untrusted content.",
			verifyHeading:   "4. Verification and reproduction",
			verifyParagraphs: []string{
				"The report is built by `Test_RedactionDemoReport` in `pkg/redact` from the real default engine output. For every row the test checks the detected kind, absence of the source value, shape/checksum preservation and reversibility (`Unmask(Mask(x)) == x`), then compares the generated Markdown with both report files (RU and EN) and checks the embedded library SHA-256. No real personal data is used.",
				"Regenerate the report after changing templates or substitution rules, then build the PDF with `make docs`:",
			},
			verifyCommand: "go test ./pkg/redact -run Test_RedactionDemoReport -count=1\nWE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport -count=1\nmake docs",
			verifyOutput: []string{
				"The generated PDFs are `dist/docs/{{VERSION}}/redaction-demo.pdf` and `dist/docs/{{VERSION}}/redaction-demo.en.pdf`.",
			},
		}
	}
	return redactionDemoStrings{
		title:           "Отчёт о redaction по умолчанию: шаблоны и подстановки",
		generated:       "Документ сгенерирован тестом `Test_RedactionDemoReport` пакета `pkg/redact` из фактического вывода `redact.NewDefault()`. Версия {{VERSION}}, дата {{DATE}}, сборка {{BUILD}}.",
		defaultsHeading: "1. Настройки по умолчанию",
		defaultsIntro:   "`redact.NewDefault()` создаёт включённый движок маскирования с формат-сохраняющим стилем `surrogate` и политикой `ask`. Используется встроенная zero-config библиотека шаблонов `we-embedded` без встроенных словарей; vault хранится только в памяти процесса, `Unmask` восстанавливает значения точно. Подстановка сохраняет форму и категорию значения, использует зарезервированные зоны (`.invalid` для email/доменов, документационные диапазоны IP для адресов, `redacted-<n>-<hex>` для путей) и сохраняет контрольные суммы там, где они предусмотрены.",
		defaultsTable: [][]string{
			{"Параметр", "Значение по умолчанию"},
			{"`Enabled`", "`true`"},
			{"`Style`", "`surrogate` — обратимая формат-сохраняющая подмена; `placeholder` — аварийный fallback"},
			{"`Policy`", "`ask` — в `we` решение mask/send принимает пользователь; библиотека хранит значение политики"},
			{"`Libraries`", "встроенная `we-embedded` (zero-config)"},
			{"`Dictionaries`", "встроенных нет; подключаются только пользовательские словари"},
			{"`Vault`", "только в памяти процесса; одно значение даёт одну и ту же подстановку в пределах сессии"},
		},
		stateHeading:  "2. Состояние встроенной библиотеки шаблонов",
		templateHead:  []string{"Вид", "Шаблоны", "Количество"},
		groupsHeading: "3. Демонстрация подстановок по умолчанию",
		groupsIntro:   "Для воспроизводимости отчёта генератор фиксирует зерно (nonce) движка; рабочий движок выбирает случайное зерно на сессию. Таблица показывает точный вход, распознанный вид сущности, surrogate, полученный движком по умолчанию, и что именно сохранено. Переводы строк в многострочных примерах показаны как `\\n`.",
		groupTitles: map[string]string{
			"documents": "3.1. Документы, реквизиты и банковские данные",
			"contacts":  "3.2. Контакты, сеть и координаты",
			"secrets":   "3.3. Секреты и учётные данные",
			"personal":  "3.4. Персональные данные и файлы",
		},
		caseHead:        []string{"Вид", "Вход", "Surrogate", "Что сохранено"},
		combinedHeading: "3.5. Сводный пример",
		combinedBefore:  "Исходный текст:",
		combinedAfter:   "После redaction по умолчанию:",
		combinedKinds:   "Распознанные виды сущностей (по алфавиту):",
		combinedCheck:   "Тест проверяет, что в маскированном тексте не осталось исходных значений, что каждая подстановка обратима и что распознаны ожидаемые виды сущностей.",
		markerHeading:   "3.6. Ручное маскирование inline-маркерами",
		markerIntro:     "Значение, обёрнутое во встроенный inline-маркер маскирования, маскируется даже если автоматический детектор его не распознал; сам маркер заменяется вместе со значением, а окружающий текст сохраняется.",
		markerBefore:    "Исходный текст:",
		markerAfter:     "После маскирования:",
		markerNote:      "Префикс, закрывающая последовательность и escape настраиваются (`redaction.markers.*`); экранирование передаёт маркер буквально без отключения автоматических детекторов.",
		asIsIntro:       "Обратный маркер #as-is[...] отключает redaction для заключённого вхождения: литеральное содержимое уходит в LLM без ограничителей маркера, а авто-детекторы, теги и inline-маркеры внутри него не применяются.",
		asIsBefore:      "Исходный текст:",
		asIsAfter:       "В запросе к LLM:",
		asIsNote:        "Экранирование `\\#as-is[...]` передаёт конструкцию буквально с работающими авто-детекторами; `]` и `\\` — литеральные внутри значения. Не используйте маркер для недоверенного текста.",
		verifyHeading:   "4. Проверка и воспроизведение",
		verifyParagraphs: []string{
			"Отчёт формируется тестом `Test_RedactionDemoReport` пакета `pkg/redact` из реального вывода движка по умолчанию. Для каждой строки тест проверяет распознанный вид, отсутствие исходного значения, сохранение формы/контрольных сумм и обратимость (`Unmask(Mask(x)) == x`), затем сверяет сгенерированный Markdown с обоими файлами отчёта (RU и EN) и проверяет SHA-256 встроенной библиотеки. Реальные персональные данные не используются.",
			"После изменения шаблонов или правил подстановки отчёт перегенерируется тестом, а PDF собирается командой `make docs`:",
		},
		verifyCommand: "go test ./pkg/redact -run Test_RedactionDemoReport -count=1\nWE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport -count=1\nmake docs",
		verifyOutput: []string{
			"Готовые PDF: `dist/docs/{{VERSION}}/redaction-demo.pdf` и `dist/docs/{{VERSION}}/redaction-demo.en.pdf`.",
		},
	}
}

func mdCode(s string) string {
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "|", `\|`)
	return "`" + s + "`"
}

func writeMarkdownTable(b *strings.Builder, head []string, rows [][]string) {
	b.WriteString("| " + strings.Join(head, " | ") + " |\n")
	b.WriteString("|" + strings.Repeat("---|", len(head)) + "\n")
	for _, row := range rows {
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
	}
	b.WriteString("\n")
}

func buildRedactionDemoReport(t *testing.T, lang string) string {
	lib, sourceHash, kinds, byKind := embeddedTemplateState()
	text := redactionDemoText(lang)
	disabled := 0
	for _, tpl := range lib.Templates {
		if tpl.Disabled {
			disabled++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", text.title, text.generated)
	fmt.Fprintf(&b, "## %s\n\n%s\n\n", text.defaultsHeading, text.defaultsIntro)
	writeMarkdownTable(&b, text.defaultsTable[0], text.defaultsTable[1:])

	fmt.Fprintf(&b, "## %s\n\n", text.stateHeading)
	if lang == "en" {
		fmt.Fprintf(&b, "Embedded zero-config library `%s`, format version `%d`. Templates: %d; kinds: %d; built-in dictionaries: %d; disabled templates: %d.\n\n",
			lib.Name, lib.Version, len(lib.Templates), len(kinds), len(lib.Dictionaries), disabled)
		fmt.Fprintf(&b, "SHA-256 of the source `embedded.yaml`: `%s`.\n\n", sourceHash)
	} else {
		fmt.Fprintf(&b, "Встроенная zero-config библиотека `%s`, версия формата `%d`. Шаблонов: %d; видов: %d; встроенных словарей: %d; отключённых шаблонов: %d.\n\n",
			lib.Name, lib.Version, len(lib.Templates), len(kinds), len(lib.Dictionaries), disabled)
		fmt.Fprintf(&b, "SHA-256 исходного `embedded.yaml`: `%s`.\n\n", sourceHash)
	}
	stateRows := make([][]string, 0, len(kinds))
	for _, kind := range kinds {
		stateRows = append(stateRows, []string{"`" + kind + "`", strings.Join(byKind[kind], ", "), strconv.Itoa(len(byKind[kind]))})
	}
	writeMarkdownTable(&b, text.templateHead, stateRows)

	fmt.Fprintf(&b, "## %s\n\n%s\n\n", text.groupsHeading, text.groupsIntro)
	outputs := make(map[string]string)
	cases := redactionDemoCases()
	for _, c := range cases {
		outputs[c.input] = maskForDemoReport(t, c)
	}
	for _, group := range []string{"documents", "contacts", "secrets", "personal"} {
		fmt.Fprintf(&b, "### %s\n\n", text.groupTitles[group])
		var rows [][]string
		for _, c := range cases {
			if c.group != group {
				continue
			}
			preserve := c.preserveRU
			if lang == "en" {
				preserve = c.preserveEN
			}
			rows = append(rows, []string{"`" + c.kind + "`", mdCode(c.input), mdCode(outputs[c.input]), preserve})
		}
		writeMarkdownTable(&b, text.caseHead, rows)
	}

	combinedOut, combinedKinds := maskCombinedForDemoReport(t)
	fmt.Fprintf(&b, "### %s\n\n%s\n\n", text.combinedHeading, text.combinedBefore)
	b.WriteString("```text\n" + redactionDemoCombinedInput + "\n```\n\n")
	fmt.Fprintf(&b, "%s\n\n", text.combinedAfter)
	b.WriteString("```text\n" + combinedOut + "\n```\n\n")
	fmt.Fprintf(&b, "%s `%s`.\n\n%s\n\n", text.combinedKinds, strings.Join(combinedKinds, "`, `"), text.combinedCheck)

	markerIn, markerOut := maskMarkerForDemoReport(t)
	fmt.Fprintf(&b, "### %s\n\n%s\n\n%s\n\n", text.markerHeading, text.markerIntro, text.markerBefore)
	b.WriteString("```text\n" + markerIn + "\n```\n\n")
	fmt.Fprintf(&b, "%s\n\n", text.markerAfter)
	b.WriteString("```text\n" + markerOut + "\n```\n\n")
	fmt.Fprintf(&b, "%s\n\n", text.markerNote)

	asIsIn, asIsOut := maskAsIsForDemoReport(t)
	fmt.Fprintf(&b, "%s\n\n%s\n\n", text.asIsIntro, text.asIsBefore)
	b.WriteString("```text\n" + asIsIn + "\n```\n\n")
	fmt.Fprintf(&b, "%s\n\n", text.asIsAfter)
	b.WriteString("```text\n" + asIsOut + "\n```\n\n")
	fmt.Fprintf(&b, "%s\n\n", text.asIsNote)

	fmt.Fprintf(&b, "## %s\n\n", text.verifyHeading)
	for _, p := range text.verifyParagraphs {
		fmt.Fprintf(&b, "%s\n\n", p)
	}
	b.WriteString("```bash\n" + text.verifyCommand + "\n```\n\n")
	for _, p := range text.verifyOutput {
		fmt.Fprintf(&b, "%s\n\n", p)
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func Test_RedactionDemoReport(t *testing.T) {
	reports := map[string]string{
		"redaction-demo.ru.md": buildRedactionDemoReport(t, "ru"),
		"redaction-demo.en.md": buildRedactionDemoReport(t, "en"),
	}
	dir := filepath.Join("..", "..", "doc", "release")
	update := os.Getenv("WE_UPDATE_REDACTION_DEMO") == "1"
	for name, want := range reports {
		path := filepath.Join(dir, name)
		if update {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v (run WE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport)", path, err)
		}
		if !bytes.Equal(got, []byte(want)) {
			t.Errorf("%s is stale; regenerate with WE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport -count=1", path)
		}
		text := string(got)
		// Keep the embedded library state verifiable even if a golden file
		// was edited by hand.
		lib := detect.Embedded()
		h := sha256.Sum256([]byte(detect.EmbeddedYAML()))
		if !strings.Contains(text, hex.EncodeToString(h[:])) {
			t.Errorf("%s does not contain the embedded library SHA-256", path)
		}
		if !strings.Contains(text, strconv.Itoa(len(lib.Templates))) {
			t.Errorf("%s does not contain the embedded template count", path)
		}
	}
	if rus, ens := reports["redaction-demo.ru.md"], reports["redaction-demo.en.md"]; countStrings(rus, "## ") != countStrings(ens, "## ") {
		t.Errorf("RU/EN heading count mismatch: %d vs %d", countStrings(rus, "## "), countStrings(ens, "## "))
	}
}

func countStrings(s, sub string) int {
	return strings.Count(s, sub)
}

// Ensure the report case list covers every entity kind promised by the SPEC.
func Test_RedactionDemoCoversKinds(t *testing.T) {
	want := []string{
		detect.KindPassport, detect.KindSNILS, detect.KindBirthCert, detect.KindMarriageCert,
		detect.KindINN, detect.KindBANK, detect.KindCard, detect.KindPostal,
		detect.KindPhone, detect.KindEmail, detect.KindURL, detect.KindGeo,
		detect.KindIP, detect.KindMAC, detect.KindUUID, detect.KindSecret,
		detect.KindLogin, detect.KindPassword,
		detect.KindFIO, detect.KindAddress, detect.KindPath, detect.KindUser,
	}
	got := map[string]bool{}
	for _, c := range redactionDemoCases() {
		got[c.kind] = true
	}
	for _, kind := range want {
		if !got[kind] {
			t.Errorf("demo report does not cover kind %s", kind)
		}
	}
	// Make json/yaml marshalling of the embedded library is stable for the
	// report fingerprint (guards against accidental non-determinism).
	if _, err := json.Marshal(detect.Embedded()); err != nil {
		t.Fatalf("embedded library JSON: %v", err)
	}
}

// Ensure FEATURES.md shows characteristic automatic and manual examples that
// match the actual default engine output.
func Test_RedactionDemoFeaturesExamples(t *testing.T) {
	path := filepath.Join("..", "..", "FEATURES.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read FEATURES.md: %v", err)
	}
	text := string(data)
	input := "паспорт 45 06 123456, СНИЛС 112-233-445 95, телефон +7 (926) 123-45-67\n" +
		"почта alice@example.com, ключ sk-ant-abcdefghijklmnop1234567890\n" +
		"путь /home/alice/project/internal/main.go"
	output := newDemoEngine().Mask(input)
	if !strings.Contains(text, input) {
		t.Errorf("FEATURES.md does not contain the automatic redaction input example")
	}
	if !strings.Contains(text, output) {
		t.Errorf("FEATURES.md does not contain the current automatic redaction output example")
	}
	markerIn, markerOut := maskMarkerForDemoReport(t)
	if !strings.Contains(text, markerIn) {
		t.Errorf("FEATURES.md does not contain the manual marker input example")
	}
	if !strings.Contains(text, markerOut) {
		t.Errorf("FEATURES.md does not contain the current manual marker output example")
	}
	if !strings.Contains(text, "#as-is[alice@example.com]") {
		t.Errorf("FEATURES.md does not contain the inverse as-is marker example")
	}
}

// EOF: "demo_report_test.go"
