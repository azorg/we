---
name: full-project-audit
description: 'Full periodic project audit: history of errors, boundaries, code, evidence and anti-regression.'
---

# Full periodic project audit

## When

Before release or certification, on schedule (at least quarterly), after
an external audit or incident, on a major trusted-boundary change, and
when verifying closure of a previous issue series. For a single change
use `../safe-go/SKILL.md` and `../security-audit/SKILL.md`; this skill is
a whole-tree and history audit.

## Preconditions

- Sources, git history, tests, build/CI configuration, all defect/
  finding/risk/decision registers and previous audit reports are
  available; security and coding norms are read (`AGENTS.md`,
  `doc/SPEC/SPEC-F-security.md`, `doc/CODING-STANDARD.md`,
  `checklists/secure-development.md`, `checklists/agent-development.md`).
- Tools: `golangci-lint`, `gosec`/Semgrep (if installed), `gitleaks`,
  `govulncheck`, `go test -race/-fuzz`, target-platform builds,
  `make check`, `make sbom-check`, `make regressions-check`,
  `make trace-check`, `make secdev-check`. A missing required tool is
  `BLOCKED` or FAIL, never a silent SKIP.

## Procedure

1. **Frame.** Record date, revision, owner, trust boundaries (what is
   untrusted on each), assets (local FS/processes, network/protocols/
   crypto, UI/platforms, configuration/secrets/installer, build/CI/
   tools/docs). Zero-trust: trust is not inherited from a zone, component
   or previous check; assume breach. Define PASS/FAIL/BLOCKED criteria and
   error classes. Use the boundary matrix in `SPEC-F` §1.1.
2. **Inventory all history.** Walk every bug, finding, register, external
   report and previous fix report. Count scope, severity/class split,
   share without class/root cause/regression and template metadata. Use a
   full list, not a sample; for each past item in the affected area verify
   actual closure (code/diff/test/build), not the document status.
   Separately look for repeat-after-fix and fix-caused regressions
   (RG-01/RG-02).
3. **Check artifacts.** For an external report extract the full text/OCR,
   reconcile item count, IDs, severity, headings and CWE with the
   original (image if in doubt); reject template CWE pairs, section
   headings and anonymous "see document" rows. Verify ID uniqueness,
   ranges, register, plan, disposition (`D-*`, review date) and PDF
   fingerprints: a hash proves version, not content; a structural check
   is still required.
4. **Class and platform matrix.** Walk all classes: FS/TOCTOU/permissions/
   temp files; bounds/panic/OOM/parsers; authentication/trust/policies;
   crypto/keys/protocols/sessions; memory/FFI/CGO/ABI/finalizers; races/
   locks/UI thread/leaks; escaping/injections/sanitizers/URL/HTML/PDF/
   terminal; secrets/redaction/logs; target platforms (Windows/X11/
   portability); build/delivery/archives/signatures/CI/dependencies;
   fail-closed/configuration/errors; resources/DoS/queues/timeouts/limits.
   For every boundary check negative paths, errors, edge values, adjacent
   modes and platforms. Zero-trust (`SPEC-F` §1.1, `REQ-SEC-058`):
   untrusted input validated before use; point-of-use check (fd/fstat,
   parse-once, no TOCTOU); fields from a less trusted source re-checked by
   the receiving side; parsed limits applied; no inherited authority/
   environment; fail-closed with a reason; limits and blast-radius
   isolation; boundary decisions logged without secrets; no test/debug
   bypasses. Look for cached/inherited trust, "inside/local/private IPC"
   as an argument, silent refusals.
5. **Evidence-backed finding.** For each real problem: ID, severity, CWE/
   class, `file:line`, mechanism and root cause, origin (own/borrowed,
   upstream patch), class measure (requirement/detector/gate/checklist),
   regression test that fails before and passes after, and adjacent
   negative/platform scenarios. Weakening a test/gate instead of fixing
   is forbidden; a residual is allowed only as an accepted risk/temporary
   decision with owner and due date.
6. **Closure and re-check.** Fix the cause, not the symptom; after a batch
   run target-platform builds/tags, `go test`/`-race`/`-fuzz`, quality/
   security/process gates and class-sweep; verify the fix did not create
   a new defect or break an existing test. Do not accept a "green" result
   without exit code and log; SKIP with a required tool is a defect.
7. **Report, plan and handoff.** Produce a separate set (audit document,
   findings/bugs list, register, wave plan, MD and PDF report with
   fingerprint), update statuses/decisions/debt/index/log. Do not mix
   external sessions; do not rewrite past reports. Return generalized
   lessons to the shared library without names/paths of closed pilots or
   secrets; a new class/gap goes to norms, checklist and skills.
8. **Final control.** Repeat all gates and builds; confirm no template
   metadata, fake PASS/SKIP, unhandled generator errors, unpinned
   external scripts or secrets. Record real commands/results and a local
   commit; push/release only on explicit owner instruction.

## Non-standard cases

- PDF without a text layer: OCR, reconcile with images and record
  uncertain places; do not invent class/line.
- False/disputed finding: refute with code/test/document, record the
  rationale, do not delete silently.
- No platform/stand/tool: `BLOCKED` with reason, owner and task; do not
  substitute general words for a check.
- Failed test/gate or register/code contradiction: stop closure, analyze
  root cause, add regression/bug, analyze RG-01/RG-02.
- Conflicting document statuses: treat as a process defect and fix the
  record together with the code.

## Forbidden

- Trusting status/report/hash without checking code, tests and builds.
- Template CWE/headings, fake PASS, SKIP without reason, weakening tests/
  gates, "later" without ID/due/decision.
- Secrets in reports/logs/argv; mixing sessions; rewriting history;
  push/release without owner instruction.

## DoD

- [ ] Frame, revision, boundaries, assets and classes recorded; zero-trust
      (untrusted input, point of use, re-check, fail-closed, bypasses)
      checked on every boundary.
- [ ] Full history of defects/findings inventoried; past closures verified
      by code/diff/tests/builds; RG-01/RG-02 accounted for.
- [ ] Artifacts/PDF/registers structurally reconciled; no template
      metadata or SKIP.
- [ ] All classes/platforms checked; findings have CWE/class, root cause,
      measure, upstream answer and BEFORE/AFTER regression.
- [ ] Builds/tests/race/gates passed with logs; class-sweep and re-check
      done; residuals only with decision and due date.
- [ ] Report/plan/statuses/index/sanitized lessons updated; local commit;
      push only on request.

## Post-mortem: no formal closure

- Do not mark a batch of findings fixed without individual `git diff`/
  code/BEFORE-AFTER test/builds; generated cards must take real CWE/
  headings from the source, not template loops.
- Check `git ls-files`/`git check-ignore` for manifests, configs and
  generated files; local file presence is not repository presence.
- Gates must check structure/evidence and fail on templates/SKIP of
  required checks; after fixes run `-count=2` and `-race` against flakes
  and analyze regressions of the fix itself.

## Re-audit lessons (Audit-10)

- Check not only the happy path but paired/platform boundaries: string
  escaping (real CR/LF vs literals), SQL `escape` in raw string, Windows
  `Lstat` before file creation/reparse/DACL, symlink/FIFO/O_NOFOLLOW/
  O_NONBLOCK, `fchmodat2` ENOSYS fallback, wrapped network errors.
- Do not trust "green" signing gates: check `git ls-files` and
  `git check-ignore` for manifests/configs, raw file bytes (CRLF),
  timeout/symlink/regular-size for scripts and external tools by SHA.
- After fixes run ALL project and module tests, `-count=2..3` against
  flakes, update goldens with the standard `-update`, and check target
  platform builds; keep open findings open, do not generate template
  CWE/statuses.

## References

- `../security-audit/SKILL.md`, `../safe-go/SKILL.md`.
- `../../AGENTS.md`, `../../doc/SPEC/SPEC-F-security.md`,
  `../../doc/CODING-STANDARD.md`, `../../checklists/secure-development.md`,
  `../../checklists/agent-development.md`, `../../templates/bug.md`,
  `../../templates/AGENT-REVIEW.md`.
