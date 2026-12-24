// File: "corpus_test.go"

package redactcli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type corpusDoc struct {
	name    string
	input   string
	secrets []string
	keep    []string
	noMask  bool
}

func corpusDocs() []corpusDoc {
	pem := "-----BEGIN RSA " + "PRIVATE KEY-----\n" +
		"MIIEowIBAAKCAQEA0123456789abcdefghijklmnopqrstuvwxyzABCDEFGH\n" +
		"-----END RSA " + "PRIVATE KEY-----\n"
	return []corpusDoc{
		{
			name:    "email",
			input:   "From: alice@example.com\nTo: bob@example.com\n\nИванов Иван Иванович, телефон +7 (926) 123-45-67.\nАдрес: г. Москва, ул. Тверская, д. 1, кв. 2.\n",
			secrets: []string{"alice@example.com", "bob@example.com", "Иванов Иван Иванович", "+7 (926) 123-45-67", "г. Москва, ул. Тверская, д. 1, кв. 2"},
			keep:    []string{"From:", "To:"},
		},
		{
			name:    "government-application",
			input:   "Заявление\nФИО: Иванов Иван Иванович\nПаспорт: паспорт 45 06 123456\nИНН: 7707083890\nСНИЛС: 112-233-445 95\nАдрес: г. Москва, ул. Тверская, д. 1, кв. 2\nТелефон: +7 (926) 123-45-67\nEmail: alice@example.com\nПолис ОМС: полис ОМС 1234567890123456\nВодительское удостоверение: водительское удостоверение 12 34 567890\n",
			secrets: []string{"Иванов Иван Иванович", "45 06 123456", "7707083890", "112-233-445 95", "+7 (926) 123-45-67", "alice@example.com", "1234567890123456", "12 34 567890"},
			keep:    []string{"Заявление", "ФИО:", "ИНН:", "СНИЛС:", "Email:"},
		},
		{
			name:    "contract",
			input:   "Договор № 42\nСторона 1: ИНН 7707083890, ОГРН 1027700132195, КПП 770701001\nБанк: БИК 044525225, расчетный счет 40702810100000000001\nIBAN: DE89370400440532013000\nАдрес: г. Москва, ул. Тверская, д. 1, кв. 2\nПаспорт: паспорт 45 06 123456\nКонтакты: alice@example.com, +7 (926) 123-45-67\n",
			secrets: []string{"7707083890", "1027700132195", "770701001", "044525225", "40702810100000000001", "DE89370400440532013000", "45 06 123456", "alice@example.com"},
			keep:    []string{"Договор", "ИНН", "IBAN:", "расчетный счет"},
		},
		{
			name:    "devops-runbook",
			input:   "Инструкция DevOps\n1. ssh admin@bastion\n2. scp ./release.tar.gz user@host:/srv/app/\n3. rsync -av deploy@10.0.0.5:/src/ /dst/\n4. Путь: /home/dev/app/config.yaml\n5. Ключ: AKIAIOSFODNN7EXAMPLE\n6. PEM:\n" + pem + "7. Пароль: password=SuperSecret123\n",
			secrets: []string{"admin@bastion", "user@host", "deploy@10.0.0.5", "/home/dev/app/config.yaml", "AKIAIOSFODNN7EXAMPLE", "MIIEowIBAAKCAQEA0123456789abcdefghijklmnopqrstuvwxyzABCDEFGH", "SuperSecret123"},
			keep:    []string{"Инструкция DevOps", "ssh ", "scp ", "rsync ", "PEM:"},
		},
		{
			name:    "ansible-playbook",
			input:   "---\n- hosts: all\n  vars:\n    ansible_user: deploy\n    ansible_host: 192.0.2.10\n    password: s3cr3t-pass\n  tasks:\n    - name: sync\n      command: rsync -av deploy@10.0.0.5:/src/ /srv/\n    - name: key\n      authorized_key: \"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890 user@laptop\"\n",
			secrets: []string{"192.0.2.10", "s3cr3t-pass", "deploy@10.0.0.5", "AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890", "user@laptop"},
			keep:    []string{"ansible_user: deploy", "hosts: all", "authorized_key:"},
		},
		{
			name:    "gitlab-github-ci",
			input:   "deploy:\n  script:\n    - ssh deploy@prod.example.com\n    - echo $TOKEN\n  token: ghp_abcdefghijklmnopqrstuvwxyz0123456789\n  key: " + pem + "  # SHA256 Fingerprint: AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89\n",
			secrets: []string{"deploy@prod.example.com", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "MIIEowIBAAKCAQEA0123456789abcdefghijklmnopqrstuvwxyzABCDEFGH", "AB:CD:EF:01:23:45:67:89"},
			keep:    []string{"deploy:", "script:", "echo $TOKEN"},
		},
		{
			name:    "markdown-doc",
			input:   "# Runbook\n\n| Field | Value |\n|---|---|\n| Contact | alice@example.com |\n| Phone | +7 (926) 123-45-67 |\n\n```yaml\npassword: my-secret\n```\n\n```mermaid\ngraph LR\nA-->B\n```\n",
			secrets: []string{"alice@example.com", "+7 (926) 123-45-67", "my-secret"},
			keep:    []string{"# Runbook", "| Field | Value |", "```mermaid", "A-->B"},
		},
		{
			name:    "country-forms",
			input:   "Китай: ID 11010519491231002X, USCC 91110108551378519H, телефон +86 13800138000\nСША: SSN 123-45-6789, EIN 12-3456789, ITIN 900-70-1234, routing 021000021, phone (415) 555-2671\nЯпония: My Number 123456789018, 法人番号 7123456789012, telephone 03-1234-5678\nVIN: 1M8GDM9AXKP042788, серийный номер AB123-CD456, IMEI: 490154203237518\n",
			secrets: []string{"11010519491231002X", "91110108551378519H", "+86 13800138000", "123-45-6789", "12-3456789", "900-70-1234", "021000021", "(415) 555-2671", "123456789018", "7123456789012", "03-1234-5678", "1M8GDM9AXKP042788", "AB123-CD456", "490154203237518"},
			keep:    []string{"Китай:", "США:", "Япония:", "VIN:", "IMEI:"},
		},
		{
			name:    "pki-ssh",
			input:   "Certificate:\n  Subject: CN=Alice, O=Example Corp, L=Moscow, ST=Region, emailAddress=alice@example.com\n  Subject Alternative Name: DNS:example.com, IP Address:192.0.2.10\n  Serial Number: 01:AB:CD:EF\n  SHA256 Fingerprint: AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89\nPrincipals: alice@example.com\nssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890 user@laptop\n",
			secrets: []string{"Alice", "Example Corp", "Moscow", "Region", "example.com", "192.0.2.10", "01:AB:CD:EF", "AB:CD:EF:01:23:45:67:89", "alice@example.com", "AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialForTestingOnly1234567890", "user@laptop"},
			keep:    []string{"Certificate:", "Subject:", "Subject Alternative Name:", "Serial Number:", "Principals:"},
		},
		{
			name:   "negative-controls",
			input:  "func main() { O=1; CN=2; ST=3 }\nconst hex = deadbeefdeadbeefdeadbeefdeadbeef\nKEEP_ME_CONTROL_9f3a\n2026-12-24 12:34:56\nserial: ABCDEF\nplain user host text\n",
			keep:   []string{"KEEP_ME_CONTROL_9f3a"},
			noMask: true,
		},
	}
}

func TestCorpusWideDocumentsRoundTripAndNoLeaks(t *testing.T) {
	dir := isolateEnv(t)
	totalSecrets := 0
	for _, doc := range corpusDocs() {
		t.Run(doc.name, func(t *testing.T) {
			dict := filepath.Join(dir, doc.name+".yaml")
			masked := runCLI(t, doc.input, "mask", "-d", dict)
			if masked.code != 0 {
				t.Fatalf("mask: code=%d err=%q", masked.code, masked.stderr)
			}
			if doc.noMask && masked.stdout != doc.input {
				t.Fatalf("negative document changed:\n%s", masked.stdout)
			}
			for _, secret := range doc.secrets {
				totalSecrets++
				if strings.Contains(masked.stdout, secret) {
					t.Errorf("secret leaked in masked output: %q", secret)
				}
			}
			for _, keep := range doc.keep {
				if !strings.Contains(masked.stdout, keep) {
					t.Errorf("non-sensitive control missing/altered: %q in %q", keep, masked.stdout)
				}
			}
			restored := runCLI(t, masked.stdout, "restore", "-d", dict)
			if restored.code != 0 || restored.stdout != doc.input {
				t.Errorf("round-trip mismatch: code=%d err=%q\nwant=%q\ngot=%q", restored.code, restored.stderr, doc.input, restored.stdout)
			}
		})
	}
	if totalSecrets == 0 {
		t.Fatal("corpus has no sensitive values")
	}
	t.Logf("corpus: docs=%d secrets=%d", len(corpusDocs()), totalSecrets)
}

func TestCorpusPlaceholderStyleRoundTrip(t *testing.T) {
	dir := isolateEnv(t)
	var input strings.Builder
	for _, doc := range corpusDocs() {
		input.WriteString(doc.input)
		input.WriteString("\n")
	}
	dict := filepath.Join(dir, "corpus-placeholder.yaml")
	masked := runCLI(t, input.String(), "mask", "--style", "placeholder", "-d", dict)
	if masked.code != 0 {
		t.Fatalf("mask: code=%d err=%q", masked.code, masked.stderr)
	}
	for _, doc := range corpusDocs() {
		for _, secret := range doc.secrets {
			if strings.Contains(masked.stdout, secret) {
				t.Errorf("secret leaked in placeholder output: %q", secret)
			}
		}
	}
	restored := runCLI(t, masked.stdout, "restore", "-d", dict)
	if restored.code != 0 || restored.stdout != input.String() {
		t.Fatalf("placeholder round-trip mismatch: code=%d err=%q", restored.code, restored.stderr)
	}
}

func TestCorpusModesAndDictionaryPermissions(t *testing.T) {
	dir := isolateEnv(t)
	dict := filepath.Join(dir, "mode.yaml")
	res := runCLI(t, "mail alice@example.com\n", "mask", "-d", dict)
	if res.code != 0 {
		t.Fatal(res.stderr)
	}
	info, err := os.Stat(dict)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("dictionary mode = %v err=%v", info, err)
	}
}

// EOF: "corpus_test.go"
