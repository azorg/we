#!/usr/bin/env python3
"""File: "secdev-check.py"

Secure development requirements gate (transfer from ai-rnd, REGULATION 6.9).

Checks presence and completeness of normative artifacts:
  * doc/SPEC/SPEC-F-security.md - assets, threat model, classes C-01..C-12,
    Go profile, internal audit of errors, SSDF/ASVS references;
  * doc/SPEC/SPEC-J-external-norms.md - section 4a SSDF/ASVS, 4b classes;
  * doc/SPEC/SPEC-R-tools.md - AI tool registry section 8;
  * doc/SPEC/SPEC-U-normative-refs.md - normative references;
  * checklists/secure-development.md - class, audit and zero-trust
    checklist;
  * checklists/agent-development.md - AI code, registry, review and
    negative checks;
  * templates/bug.md - "0. Classification" block;
  * templates/AGENT-REVIEW.md - independent review record fields;
  * doc/SPEC/SPEC.md - REQ-SEC-001..004, REQ-SEC-058;
  * doc/CODING-STANDARD.md, AGENTS.md - zero-trust and AI review rules;
  * .agents/skills/safe-go and security-audit - zero-trust frame;
  * internal audit report doc/ai/audit/*internal-audit*.md when bugs or
    findings exist.

Usage: scripts/secdev-check.py [--root DIR]
Exit codes: 0 - PASS, 1 - findings, 2 - usage error.
All messages and comments are English.
"""
import argparse
import glob
import os
import sys


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", default=os.path.dirname(
        os.path.dirname(os.path.abspath(__file__))))
    args = ap.parse_args(argv)
    root = os.path.abspath(args.root)
    errors = []

    def read(rel):
        path = os.path.join(root, rel)
        if not os.path.isfile(path):
            errors.append("missing %s" % rel)
            return ""
        with open(path, encoding="utf-8") as fh:
            return fh.read()

    def require_tokens(rel, tokens):
        text = read(rel)
        if not text:
            return
        for tok in tokens:
            if tok not in text:
                errors.append("%s: missing %r" % (rel, tok))

    require_tokens("doc/SPEC/SPEC-F-security.md", (
        "Активы", "Модель угроз", "C-01", "C-12", "Go-профиль",
        "Внутренний аудит", "SSDF", "ASVS", "Zero-trust",
        "REQ-SEC-058", "недоверенный вход", "точке использования",
        "перепровер",
    ))
    require_tokens("doc/SPEC/SPEC-J-external-norms.md", (
        "4a.", "SSDF", "ASVS", "4b.", "C-01", "NOT_APPLICABLE",
        "Zero-trust",
    ))
    require_tokens("doc/SPEC/SPEC-U-normative-refs.md", (
        "ISO 9001", "ГОСТ Р 56939", "NIST SSDF", "OWASP ASVS", "CWE",
    ))
    require_tokens("checklists/secure-development.md", (
        "Внутренний аудит", "Повторяющийся класс", "C-01", "C-12",
        "Go-профиль", "RG-01", "RG-02", "Zero-trust", "недоверенный",
        "точке использования", "abuse",
    ))
    require_tokens("templates/bug.md", (
        "Классификация ошибки", "Класс/CWE",
        "Мера предотвращения класса", "Повтор класса?",
    ))
    require_tokens("templates/AGENT-REVIEW.md", (
        "Модель/версия", "Независимое ревью", "снимок", "PASS",
    ))
    require_tokens("checklists/agent-development.md", (
        "Угрозы и границы", "ИИ-код", "AGENT-REVIEW", "Zero-trust",
        "самоподписания",
    ))
    require_tokens("doc/SPEC/SPEC-R-tools.md", (
        "Инструментальный реестр ИИ", "R-AI-01", "AGENT-REVIEW",
        "не раскрывается", "поставку",
    ))
    require_tokens("doc/SPEC/SPEC.md", (
        "REQ-SEC-001", "REQ-SEC-002", "REQ-SEC-003", "REQ-SEC-004",
        "REQ-SEC-058",
    ))
    require_tokens("doc/CODING-STANDARD.md", (
        "Zero-trust", "14.7", "AGENT-REVIEW",
    ))
    require_tokens("AGENTS.md", (
        "Zero-trust", "AGENT-REVIEW", "ИИ-код",
    ))
    require_tokens(".agents/skills/safe-go/SKILL.md", (
        "C-01", "C-12", "Go", "safe_go_scan", "Zero-trust",
        "point of use", "abuse", "REQ-SEC-058",
    ))
    require_tokens(".agents/skills/security-audit/SKILL.md", (
        "C-01", "C-12", "RG-01", "RG-02", "Zero-trust",
        "point of use", "abuse", "REQ-SEC-058",
    ))

    # Internal audit of all errors: report required when bugs/findings exist.
    bugs = glob.glob(os.path.join(root, "doc/ai/bugs/[0-9]*.md"))
    findings = glob.glob(os.path.join(root, "doc/ai/audit/findings/*.md"))
    findings += glob.glob(os.path.join(root, "doc/ai/audit/[0-9]*.md"))
    reports = glob.glob(os.path.join(
        root, "doc/ai/audit/*internal-audit*.md"))
    if bugs or findings:
        if not reports:
            errors.append(
                "missing internal audit report "
                "doc/ai/audit/YYYY-MM-internal-audit-*.md")
        else:
            text = "\n".join(
                open(p, encoding="utf-8").read() for p in reports)
            for tok in ("C-01", "Охват", "Повтор"):
                if tok not in text:
                    errors.append(
                        "internal audit report: missing %r" % tok)

    if errors:
        for e in errors:
            print("FAIL: %s" % e, file=sys.stderr)
        return 1
    print("secdev-check: ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
