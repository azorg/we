---
name: security-audit
description: 'Security audit of code and requirements: error classes, evidence, internal audit of all defects; use before release, after an incident or when checking audit readiness.'
---

# Security audit of code and requirements

## When

Before release; after an incident, external audit or review; during an
internal audit of all errors (at least quarterly); when a trusted
boundary changes; when checking audit readiness. For writing/reviewing
code use `../safe-go/SKILL.md`. This skill checks compliance and does
not replace development.

## Preconditions

- Read project SPEC-F (assets, trust boundaries §1.1, classes
  C-01..C-12, threat model, internal audit, Go profile), SPEC-J section
  4a/4b, defect/audit/debt registers.
- Sources, tests, build/CI config, gate reports and finding history
  (internal and external), exception registry are available.
- Tools: `golangci-lint`, `gosec`/Semgrep, `gitleaks`, `govulncheck`,
  `go test -race`, `go test -fuzz`, `make check`/`make sast-gate`/
  `make safe-go-scan`; a missing tool is recorded as `BLOCKED` or FAIL
  with `SAST_REQUIRE=1`, never as "clean".

## Procedure

1. **Audit frame:** assets, trust boundaries (trusted/untrusted on each,
   including IPC, configuration, file, env, cache, provider response),
   attacker and failure models, safety/security classes, applicable
   REQ/INV/AC; record it in the report before checks. For each class
   define PASS/FAIL criteria. Zero-trust: trust is not inherited from a
   zone/component/previous check; assume breach.
2. **Requirement matrix:** class/REQ -> SPEC requirement -> code ->
   test/gate -> evidence (log/regression/protocol). An empty cell is a
   finding (no requirement, no check, no evidence).
3. **Check classes in code (common + Go):**
   - C-01 paths/symlinks/TOCTOU/temp files/permissions/archives;
   - C-02 bounds/panic/OOM/limits of parsing and attachments;
   - C-03 authentication/authorization/trust/chain/pins/revocation;
   - C-04 cryptography: algorithm/key/curve/subgroup/IV/MAC/seed;
   - C-05 memory/FFI/CGO/unsafe/ABI 32-64/KeepAlive/finalizers;
   - C-06 races/locks/UI thread/goroutine leaks/context;
   - C-07 escaping/injections/sanitizing/commands/URL/bracketed paste;
   - C-08 secrets/logs/redaction/permissions/clipboard/export;
   - C-09 platforms (Windows ACL/X11/etc.);
   - C-10 build/delivery/signatures/digests/installer/CI;
   - C-11 fail-open/config/duplicate env/ignored errors;
   - C-12 resources/DoS/queues/timeouts/cleanup/load.
   Look not only for function presence but also for edge conditions,
   errors, platform assumptions and tests.
3a. **Zero-trust by boundary (`SPEC-F` §1.1, `REQ-SEC-058`, REGULATION
   §6.9):** for each boundary in the matrix, list crossings and verify:
   the untrusted input, asset, refusal and attacker are named;
   validation of type/length/range/format/permissions happens before
   use; the check happens at the point of use (fd/fstat, parse-once, no
   TOCTOU/reopen by path); a field from a less trusted source is
   re-checked by the receiving side; parsed limits are applied, not
   lost; no implicit authority and inherited environment; fail-closed
   with a reason (unknown option — error); limits and blast-radius
   isolation; boundary decisions are logged without secrets (library
   returns a structured decision); no test/debug bypasses. Look for
   inherited and cached trust, stale trust, "inside/local/private IPC"
   as an argument, silent refusals/skips and source substitution.
4. **Requirement validation:** each rule has (a) a step in the moment
   (skill/checklist/template), (b) a machine check or review criterion
   with evidence, (c) a negative/regression test (red before, green
   after). Missing any element means the requirement does not work and
   is a finding.
5. **Repeats and classes:** compare findings with history (internal and
   external audits, QA, review, defects); a class with 2+ findings
   requires a SPEC requirement + detector/gate or checklist + regression
   test; verify that past fixes were not local-only (class-sweep across
   packages/platforms). Separately check RG-01/RG-02: a defect reproduced
   after a fix or an incomplete close, and a fix that created a new
   defect; verify why the test/gate did not catch it and whether there is
   a regression for the side effect/class-sweep.
6. **Gates and CI:** verify they actually run (not disabled, no
   `allow_failure`); no fake PASS/SKIP; `SAST_REQUIRE=1`; safe path
   handling; scanner versions pinned; artifacts and executables outside
   git; secrets checked in history/index.
6a. **Classification control pass:** after primary classification,
   re-check each real problem/finding: does it have an explicit class
   (C-01..C-12, CWE/C-NN, F/T/P/B or a new class); are there gaps or
   mixed classes; `unclassified` -> reclassification, a new class or
   "for analysis" with ID/deadline. Repeat until zero gaps; record the
   result.
7. **Findings:** for each one: ID, severity (P0/P1/P2), class CWE/C-NN,
   safety/security axis, boundary, code (`file:line`), mechanism, root
   cause, class measure (requirement/detector/gate/checklist),
   regression test, status/disposition, upstream answer for forks.
   "Compliant" without a requirement and evidence is forbidden.
8. **Report and actions:** report by the project audit template;
   internal audit covers ALL errors and includes a class/recurrence
   table; action plan with owner and deadline; verify completed measures
   by rerun; update SPEC-F/checklist/skill for a new class or gap.

## Non-standard cases

- No sources/stand/access: `BLOCKED` with reason in the report; do not
  substitute an assumption for a check.
- False finding: confirm by refutation (code/test/document), lower the
  class and record; do not delete silently.
- Disputed boundary/accepted risk: `D-*` with reason, owner and review
  date; the report records the residual, not a gap.
- External audit: transfer findings without loss, give root cause and
  upstream answer; fixes go through defect reports with regression.

## Forbidden

- Weakening a rule/gate for a green report; hiding findings.
- Claiming "compliant/certified" without a certificate.
- Treating a checkbox as evidence without a link/log.
- Limiting to a local fix without class check and regression.

## DoD

- [ ] Frame, assets, boundaries and safety/security classes recorded.
- [ ] Requirement matrix class/REQ -> code -> test/gate -> evidence
      filled; empty cells are findings with IDs.
- [ ] All applicable C-01..C-12 and the Go profile checked.
- [ ] Zero-trust checked for every boundary (`SPEC-F` §1.1):
      point of use, low-trust re-check, fail-closed, minimum privilege,
      abuse/TOCTOU/fuzz tests; no inherited/stale trust.
- [ ] Repeats compared with history; repeated classes have a measure.
- [ ] Classification control pass repeated until zero gaps (or
      explicitly deferred); classification audit record updated.
- [ ] RG-01/RG-02 identified, marked and analyzed separately.
- [ ] Gates/CI checked for actual execution and fake PASS.
- [ ] Findings have ID, severity, class, root cause, measure,
      regression, disposition; report and evidence attached.
- [ ] Completed measures verified by rerun; classes/gaps returned to
      SPEC-F/checklist/skill.

## References

- `../safe-go/SKILL.md`, `../context-index/SKILL.md`.
- `../../AGENTS.md`, `../../doc/CODING-STANDARD.md`.
- `../../doc/SPEC/SPEC-F-security.md`, `../../doc/SPEC/SPEC-J-external-norms.md`.
- `../../checklists/secure-development.md`, `../../templates/bug.md`.
