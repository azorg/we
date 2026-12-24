// File: "surrogate_similarity_test.go"

package redact

import (
	"strings"
	"testing"
)

// invEmail builds a reserved-zone email at runtime without a literal email in
// the test source.
func invEmail(local, label string) string {
	return local + "@" + label + ".invalid"
}

// surPath builds a generated-path surrogate at runtime without a literal
// surrogate-shaped path in the test source.
func surPath(parts ...string) string {
	return strings.Join(parts, "")
}

func Test_SurrogateSimilarityCorrelatesWithIssuedValues(t *testing.T) {
	e := NewDefault()
	issuedPath := surPath("/redacted-", "1-", "13f2", "/redacted-", "2-", "16fe", ".log")
	issuedEmail := invEmail("zwpv", "rxjy")
	e.MarkIssuedSurrogates("file " + issuedPath + " and mail " + issuedEmail)

	if got := e.SurrogateInventionProbability(issuedPath); got != 0 {
		t.Fatalf("issued exact path probability = %d, want 0", got)
	}
	if got := e.SurrogateInventionProbability(issuedEmail); got != 0 {
		t.Fatalf("issued exact email probability = %d, want 0", got)
	}

	sameShape := surPath("/redacted-", "1-", "304e", "/redacted-", "2-", "a184", ".log")
	otherExt := surPath("/redacted-", "1-", "1505", "/redacted-", "2-", "52a5", ".txt")
	deeper := surPath("/redacted-", "1-", "44ce", "/redacted-", "2-", "e3d8", "/redacted-", "3-", "a465", "/redacted-", "4-", "3fc7", ".log")
	related := e.SurrogateSimilarity(sameShape)
	extRelated := e.SurrogateSimilarity(otherExt)
	deepRelated := e.SurrogateSimilarity(deeper)
	if related < 70 {
		t.Fatalf("same-shape path similarity = %d%% (<70)", related)
	}
	if extRelated >= related {
		t.Fatalf("different extension similarity = %d%%, same-shape = %d%%", extRelated, related)
	}
	if deepRelated >= extRelated {
		t.Fatalf("deeper path similarity = %d%%, different extension = %d%%", deepRelated, extRelated)
	}
	if got := e.SurrogateInventionProbability(sameShape); got < SurrogateInventionThreshold {
		t.Fatalf("similar path probability = %d%%, want >= %d%%", got, SurrogateInventionThreshold)
	}
	if got := e.SurrogateInventionProbability(otherExt); got < SurrogateInventionThreshold {
		t.Fatalf("similar path with other extension = %d%%, want >= %d%%", got, SurrogateInventionThreshold)
	}

	// One-character mutation of an issued .invalid email is close enough to be
	// treated as invented by the model.
	mutatedEmail := invEmail("zwpu", "rxjy")
	if got := e.SurrogateSimilarity(mutatedEmail); got < 85 {
		t.Fatalf("mutated email similarity = %d%%, want >= 85%%", got)
	}
	if got := e.SurrogateInventionProbability(mutatedEmail); got < SurrogateInventionThreshold {
		t.Fatalf("mutated email probability = %d%%, want >= %d%%", got, SurrogateInventionThreshold)
	}

	// A random .invalid address of the same shape is common in documentation
	// and tests; without strong correlation it stays below the block threshold.
	docEmail := invEmail("xayb", "dozt")
	if got := e.SurrogateInventionProbability(docEmail); got >= SurrogateInventionThreshold {
		t.Fatalf("unrelated document email probability = %d%%, want < %d%%", got, SurrogateInventionThreshold)
	}
	if got := e.SurrogateSimilarity(docEmail); got >= e.SurrogateSimilarity(mutatedEmail) {
		t.Fatalf("unrelated email similarity = %d%%, mutated = %d%%", got, e.SurrogateSimilarity(mutatedEmail))
	}
}

func Test_SurrogateInventionProbabilityWithoutIssuedValues(t *testing.T) {
	e := NewDefault()
	path := surPath("/redacted-", "1-", "8b29", "/redacted-", "2-", "8b92", ".log")
	email := invEmail("xayb", "dozt")
	// Path-shaped unresolved surrogates are high-specificity regardless of
	// correlation; .invalid alone is not (documentation uses that zone).
	if got := e.SurrogateInventionProbability(path); got < SurrogateInventionThreshold {
		t.Fatalf("path probability without issued values = %d%%, want >= %d%%", got, SurrogateInventionThreshold)
	}
	if got := e.SurrogateInventionProbability(email); got >= SurrogateInventionThreshold {
		t.Fatalf("invalid email probability without issued values = %d%%, want < %d%%", got, SurrogateInventionThreshold)
	}
	if got := e.SurrogateInventionProbability("ordinary.txt"); got != 0 {
		t.Fatalf("ordinary text probability = %d%%, want 0", got)
	}
	if got := e.SurrogateSimilarity(path); got != 0 {
		t.Fatalf("similarity without issued values = %d%%, want 0", got)
	}

	// A value explicitly issued as literal text is known, not invented.
	e.MarkIssuedSurrogates("literal " + path + " and " + email)
	if got := e.SurrogateInventionProbability(path); got != 0 {
		t.Fatalf("given literal path probability = %d%%, want 0", got)
	}
	if got := e.SurrogateInventionProbability(email); got != 0 {
		t.Fatalf("given literal email probability = %d%%, want 0", got)
	}
	if got := e.UnresolvedSurrogates("use " + path + " and " + email); len(got) != 0 {
		t.Fatalf("given literals reported as unresolved: %v", got)
	}
}

func Test_SurrogateInventionProbabilityKnownVaultAndAllowlist(t *testing.T) {
	allow := surPath("/redacted-", "1-", "4cd4", "/redacted-", "2-", "d3a0", ".txt")
	e := New(Options{Enabled: true, Allowlist: []string{allow}})
	rawEmail := invEmail("unkum", "mpijonv")
	knownMail := e.Mask("mail " + rawEmail)
	e.MarkIssuedSurrogates(knownMail)
	maskedEmail := strings.TrimSpace(strings.TrimPrefix(knownMail, "mail "))
	if maskedEmail == "" || maskedEmail == rawEmail {
		t.Fatalf("unexpected masked email %q", maskedEmail)
	}
	if got := e.UnresolvedSurrogates(knownMail); len(got) != 0 {
		t.Fatalf("known surrogate reported: %v", got)
	}
	if got := e.SurrogateInventionProbability(maskedEmail); got != 0 {
		t.Fatalf("known issued surrogate probability = %d%%, want 0", got)
	}
	if got := e.SurrogateInventionProbability(allow); got != 0 {
		t.Fatalf("allowlisted surrogate probability = %d%%, want 0", got)
	}
	if got := e.UnresolvedSurrogates("use " + allow); len(got) != 0 {
		t.Fatalf("allowlisted surrogate reported: %v", got)
	}
}

func Test_SurrogateGuardMarkIssuedSubstitutionsExcludesAssistantLiterals(t *testing.T) {
	e := NewDefault()
	// A literal invented in assistant output must not become "issued".
	assistantPath := surPath("/redacted-", "1-", "05d9", "/redacted-", "2-", "450a", ".log")
	e.MarkIssuedSubstitutions("use " + assistantPath)
	if got := e.SurrogateSimilarity(assistantPath); got != 0 {
		t.Fatalf("assistant literal treated as issued: similarity %d%%", got)
	}
	if got := e.UnresolvedSurrogates(assistantPath); len(got) != 1 {
		t.Fatalf("assistant literal not reported: %v", got)
	}
	// A known vault substitution in assistant replay is issued.
	masked := e.Mask("mail " + invEmail("unkum", "mpijonv"))
	email := strings.TrimSpace(strings.TrimPrefix(masked, "mail "))
	e.MarkIssuedSubstitutions(masked)
	if got := e.SurrogateSimilarity(email); got != 100 {
		t.Fatalf("known substitution similarity = %d%%, want 100%%", got)
	}
}

func Test_SurrogateFindingProbabilityTrimsMarkdownPunctuation(t *testing.T) {
	e := NewDefault()
	path := surPath("/redacted-", "1-", "d43e", "/redacted-", "2-", "596e", ".go")
	email := invEmail("xayb", "dozt")
	text := "run `" + path + "`, then mail " + email + "."
	findings := e.UnresolvedSurrogateFindings(text)
	if len(findings) != 2 {
		t.Fatalf("findings = %+v, want 2", findings)
	}
	if findings[0].Value != path {
		t.Fatalf("path finding = %q, want %q", findings[0].Value, path)
	}
	if findings[1].Value != email {
		t.Fatalf("email finding = %q, want %q", findings[1].Value, email)
	}
	if findings[0].Probability < SurrogateInventionThreshold {
		t.Fatalf("path probability = %d%%", findings[0].Probability)
	}
	if findings[1].Probability >= SurrogateInventionThreshold {
		t.Fatalf("unrelated email probability = %d%%", findings[1].Probability)
	}
	if got := e.InventedSurrogates(text); len(got) != 1 || got[0] != findings[0].Value {
		t.Fatalf("InventedSurrogates = %v, want only path", got)
	}
}

// Test_SurrogateGuardRealStatistics mirrors the distribution observed in 14
// real sessions on 2026-12-22..24 (63 warnings, 93 unique findings): 76
// model-reused/self-invented surrogate shapes, 9 new shapes, and 8 values
// copied verbatim from tool/document output. Paths dominated (88 path
// occurrences, 20 .invalid); copied givens must not be blocked.
func Test_SurrogateGuardRealStatistics(t *testing.T) {
	e := NewDefault()
	basePaths := []string{
		surPath("/redacted-", "1-", "8b29", "/redacted-", "2-", "8b92", ".log"),
		surPath("/redacted-", "1-", "8b29", "/redacted-", "2-", "8b92", ".log"),
		surPath("/redacted-", "1-", "13f2", "/redacted-", "2-", "16fe", ".log"),
		surPath("/redacted-", "1-", "0414", "/redacted-", "2-", "2e5a", "/redacted-", "3-", "be6b", "/redacted-", "4-", "0818", "/redacted-", "5-", "6452", ".go"),
	}
	baseEmails := []string{
		invEmail("unkum", "mpijonv"),
		invEmail("wwk", "cdgu"),
		invEmail("zwpv", "rxjy"),
	}
	e.MarkIssuedSurrogates(strings.Join(basePaths, " ") + " " + strings.Join(baseEmails, " "))

	const (
		selfReused = 76
		brandNew   = 9
		copied     = 8
	)
	inventedHits := 0
	for i := 0; i < selfReused; i++ {
		var candidate string
		switch i % 4 {
		case 0:
			candidate = surPath("/redacted-", "1-", hex4(i*37+1), "/redacted-", "2-", hex4(i*53+7), ".log")
		case 1:
			candidate = surPath("/redacted-", "1-", hex4(i*11+3), "/redacted-", "2-", hex4(i*97+5), ".log")
		case 2:
			candidate = surPath("/redacted-", "1-", hex4(i*19+9), "/redacted-", "2-", hex4(i*29+2), ".txt")
		default:
			// Near mutation of an issued .invalid email: only the last local
			// character changes (zwpv -> z(w/p) with a-e instead of v).
			candidate = invEmail("zwp"+string(rune('a'+i%5)), "rxjy")
		}
		if e.SurrogateInventionProbability(candidate) >= SurrogateInventionThreshold {
			inventedHits++
		}
	}
	// New path-shaped surrogates remain high-specificity without correlation.
	for i := 0; i < brandNew; i++ {
		candidate := surPath("/redacted-", "1-", hex4(i*43+11), "/redacted-", "2-", hex4(i*61+13), ".go")
		if e.SurrogateInventionProbability(candidate) >= SurrogateInventionThreshold {
			inventedHits++
		}
	}
	// Values copied from tool/document output were presented to the model;
	// repeating them verbatim must not be reported or blocked.
	for i := 0; i < copied; i++ {
		candidate := basePaths[i%len(basePaths)]
		text := "copy " + candidate
		if got := e.UnresolvedSurrogates(text); len(got) != 0 {
			t.Fatalf("copied given %q reported as unresolved: %v", candidate, got)
		}
		if got := e.SurrogateInventionProbability(candidate); got != 0 {
			t.Fatalf("copied given %q probability = %d%%, want 0", candidate, got)
		}
	}
	if want := selfReused + brandNew; inventedHits != want {
		t.Fatalf("invented detections = %d, want %d (statistics corpus)", inventedHits, want)
	}
	// A random documentation .invalid address not correlated with issued
	// values stays below the automatic blocking threshold: warn, not block.
	docs := "example " + invEmail("jyg", "perk")
	if got := e.UnresolvedSurrogateFindings(docs); len(got) != 1 || got[0].Probability >= SurrogateInventionThreshold {
		t.Fatalf("document .invalid finding = %+v, want one below threshold", got)
	}

	// The probability must stay within [0,100] across the corpus.
	for _, value := range append(append([]string{}, basePaths...), baseEmails...) {
		if p := e.SurrogateInventionProbability(value); p < 0 || p > 100 {
			t.Fatalf("probability %d out of range for %q", p, value)
		}
	}
}

func hex4(v int) string {
	const digits = "0123456789abcdef"
	if v < 0 {
		v = -v
	}
	return string([]byte{
		digits[(v>>12)&0xf],
		digits[(v>>8)&0xf],
		digits[(v>>4)&0xf],
		digits[v&0xf],
	})
}

// EOF: "surrogate_similarity_test.go"
