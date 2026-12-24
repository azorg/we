---
name: safe-go
description: 'Safe Go development: safety, security, boundaries, filesystem, FFI, crypto and secrets; use for any trusted-boundary Go change, review, or before tagging.'
---

# Safe Go development (safety + security)

## When

Any Go change on a trusted boundary: parsing untrusted input, filesystem
and permissions, network/protocols, cryptography and secrets, FFI/CGO/
unsafe, concurrency, build and delivery. Also for review and before a tag.
For auditing finished code use `../security-audit/SKILL.md`.

## Preconditions

- Read the project norms: `doc/SPEC/SPEC-F-security.md` (classes
  C-01..C-12, Go profile), `checklists/secure-development.md`,
  `doc/CODING-STANDARD.md` (§17 blank lines), `AGENTS.md` and the project SPEC.
- Know classes C-01..C-12 and the safety/security distinction.
- Tools: Go from `go.mod`, `gofmt`/`go vet`, `golangci-lint`, `gosec`
  (if installed), `gitleaks`, `govulncheck`, `go test`/`-race`/`-fuzz`,
  `tools/safe_go_scan.py` (`make safe-go-scan`).

## Procedure

1. **Boundary and asset:** name the untrusted input, asset, failure and
   attacker; identify classes C-01..C-12 and SPEC-F requirements; state
   safety (failure/error) and security (malicious action) explicitly.
2. **Input and boundaries:** check type, length, range and format at the
   boundary; check `count`/`len` before `make`/slices/loops; use
   `io.LimitReader` and limits for buffers, queues, iterations, nesting;
   set timeouts and deadlines; errors must not leak internals.
3. **Files and OS:** validate path components and symlinks;
   `O_NOFOLLOW` + `fstat` for `.lock`/target files; `IsRegular()` and a
   size limit before reading (reject FIFO/devices); atomic write keeps
   owner and mode and fsyncs the directory; private temp dirs 0700/0600;
   predictable names in shared `/tmp` are forbidden; code and executables
   are not taken from `/tmp`; under root check owner/parent components.
4. **Concurrency:** ownership of goroutines, channels and buffers;
   context is the first argument; cancellation and timeout; no
   fire-and-forget, leaks or `init()` goroutines; shared fields under a
   mutex; no blocking calls under `Mutex`; UI/window APIs only through the
   main thread (`Do`/dispatch); lock order documented; `-race` and leak
   tests.
5. **Memory, FFI, ABI:** `unsafe`/CGO only with justification and a size
   test; `runtime.KeepAlive`/finalizers for native objects; bounds
   `len(dst) >= len(src)` and exact IV/MAC checks; layouts and `uintptr`
   are machine-dependent (test 32- and 64-bit); `pack`/ABI/DLL via
   allowlist; initialize library multithreading before calls.
6. **Crypto and secrets:** only vetted libraries/providers, no homemade
   crypto; randomness for secrets is `crypto/rand` (not `math/rand`);
   explicit algorithm, key, curve, subgroup, UKM/IV/MAC tag; fail-closed
   on error; secrets never in code/argv/logs/reports/JSON, files 0600,
   clear buffers, redaction, confirmation for dangerous actions
   (clipboard/paste).
7. **Escaping, injections, logs:** external commands via
   `exec.CommandContext` without shell or by allowlist; reject leading
   `-` and glob/comment forms; sanitize C0/C1/CSI/OSC/Bidi; normalize
   CR/LF/Unicode separators before checks; `\n` and `\r` in paste; exit
   bracketed paste; allowlist link schemes; names and logs escaped;
   debug of untrusted streams only by explicit option.
8. **Resources and failure:** limits for connections/goroutines/channels/
   buffers/queues; coalesce notifications; clean up clients/forwards/
   temp files on exit and error; fail-closed by default; every config
   option is applied or rejected; errors are not swallowed; duplicate
   env/privsep settings rejected.
9. **Build, dependencies, CI:** versions pinned, `go mod verify`,
   `govulncheck ./...`, SCA/licenses, no duplicates or local copies;
   `SAST_REQUIRE=1` (missing scanner is FAIL, not SKIP); safe `xargs`
   (`-0`/`-d`); artifacts/executables outside git; secrets only through
   the secret manager.
10. **Tests and evidence:** a negative test for each class (failure/bad
    input/expiry/foreign key/overflow), fuzz for parsers, `-race` for
    concurrency, 32/64 for ABI; regression test fails BEFORE and passes
    AFTER; before closing, sweep the class across the project; repeat
    class (2+) requires a SPEC requirement and gate/detector or checklist
    plus regression; record class/CWE, root cause, measure and result in
    `doc/ai/bugs/` or a QA protocol.

## Non-standard cases

- Tool missing locally: `SKIP` is allowed only when CI definitely runs
  the same check; otherwise FAIL and record it in the report.
- False positive: exception only in a named list with reason, decision
  ID, owner and due date; do not disable the rule.
- Cannot fix now: decision/defect/debt with date and owner; "later" or
  "accepted risk" without a record is forbidden.
- Borrowed/forked code: state the upstream answer (`UPSTREAM`/`CORE`/
  `MIXED`) and check imported boundaries.

## Forbidden

- `panic`/`log.Fatal` in a library; ignored `error`; `//nolint` without
  reason/ID/due date; homemade crypto and `math/rand` for secrets.
- Secrets in argv/env/logs/tests/artifacts; predictable `/tmp`; `exec`
  through a shell; a "green" gate without a check (`SAST_REQUIRE=1`).
- Closing a defect without a regression test and class measure;
  weakening a checklist/gate instead of fixing code; ignoring RG-01/
  RG-02 (repeat after fix or new defect caused by a fix).

## DoD

- [ ] Boundary/assets/classes and safety/security are named; SPEC-F
      Go profile is accounted for.
- [ ] Input, paths/OS, resources, concurrency, FFI/ABI, crypto, secrets,
      escaping and config checked by steps 2-8.
- [ ] Negative tests, fuzz (parsers), `-race` (concurrency), regression
      BEFORE/AFTER; class-sweep done.
- [ ] `gofmt`/`go vet`/`golangci-lint`/`gosec`/`govulncheck`/`gitleaks`
      or `make sast-gate`/`make safe-go-scan` PASS or justified `SKIP` in
      CI; `make blanklines-check` PASS (CODING-STANDARD §17).
- [ ] Class/CWE, root cause, class measure and evidence recorded.

## References

- `../security-audit/SKILL.md`, `../context-index/SKILL.md`.
- `../../AGENTS.md`, `../../doc/CODING-STANDARD.md`.
- `../../doc/SPEC/SPEC-F-security.md`, `../../doc/SPEC/SPEC-J-external-norms.md`,
  `../../checklists/secure-development.md`, `../../templates/bug.md`.
- `../../scripts/secdev-check.py`, `../../tools/safe_go_scan.py`.
