---
id: redaction
title: Sensitive data masking (redaction)
summary: What it is, how it works, policies, templates, markers and preview
tags: [redaction, masking, privacy, pii, secrets, templates]
---

# Sensitive data masking (redaction)

## What it is and why

`redaction` is a layer between the agent and the model: sensitive data
(secrets, tokens, passwords, personal data, bank details, paths outside the
workspace) is replaced with substitutions before the request reaches the
provider and restored on the way back to tools and the user. Raw values never
reach sessions, logs or the audit journal.

## How it works

1. **Detection.** Built-in template library (`we-embedded`), country and
   category rules, dictionaries and inline markers; conservative by design:
   better to miss than to distort data.
2. **Policy.** `redaction.policy`: `ask` (default — ask the user when
   candidates exist), `mask` (always mask), `send` (send unmasked).
3. **Substitution.** Default `surrogate` — format-preserving reversible
   replacement (phone, email, path, URL, card, INN, SNILS, IBAN and others)
   with valid checksums; `placeholder` — emergency style (opaque tokens).
4. **Restoration.** Local in-memory vault, unmasking of the answer to the
   user and of tool arguments; sessions, logs and audit store masked text.

## Policies and menu

- `we redaction status`, `/redaction status` — state, effective policy and
  source (`user|project|session`).
- Under policy `ask` the TUI shows candidates in a menu: `m` mask all,
  `a` send all, `d` send; scope `once/session/project/global`.
- `we config redaction.policy mask` / `/config redaction.policy mask` —
  switch the policy; the footer shows `<policy>/<source>` when it is not `ask`.
- `we redaction preview`, `/preview-request`, `we run --preview-request` —
  preview the masked request without sending.

## Markers and exceptions

- Inline marker `…` forces masking of the enclosed text; reverse marker `...`
  disables masking for the span; `#hide[...]` passes a marker literally;
  escaping — `\`; configured in `redaction.markers.*` (`enabled`, `prefix`, `as-is-prefix`, `close`, `escape`).
- `redaction.allowlist` — permanent exceptions (paths, domains, values).
- `redaction.surrogate-guard` (`auto|off|warn|reject`, default `auto`) protects
  changing tools from invented synthetic paths and `.invalid` domains; `auto`
  estimates invention probability (0..100%) by correlating with values issued
  to the model and cancels the call at >=80%, otherwise warns; `warn` only
  warns, `reject` denies all such calls, `off` disables the guard.

## Templates, dictionaries and the redact utility

- Template library: built-in zero-config, external YAML/JSON/TXT or a
  settings file; a template = expression + sensitive capture + replacement
  rule (character classes, checksums, structural generators).
- Dictionaries are user-provided (names, addresses, organizations); file
  `0600`, unencrypted, atomic write.
- Separate `redact` utility: `redact mask`/`restore` for files and streams,
  Markdown rendering only with `--render`, same library and `redaction`
  settings.
- Full library format: full manual `manual`, appendix B.
