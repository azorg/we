#!/usr/bin/env python3
"""Build IDEA.pdf for We Extend (we) from IDEA.md.

Version is read from the project VERSION.txt and must match the
`| Версия | ... |` field in IDEA.md. The PDF embeds the IDEA-SHA256
fingerprint checked by scripts/check-scaffold.sh.

Usage:
  python3 tools/build_idea_pdf.py [--weasyprint PATH] [--chromium PATH]

Requires pandoc and one of: WeasyPrint, Chromium, LibreOffice.
The Markdown source stays the source of truth; the PDF is derived.
"""
import argparse
import hashlib
import html
import os
import re
import shutil
import subprocess
import sys
import tempfile

CSS = r"""
@page {
  size: A4;
  margin: 20mm 17mm 20mm 17mm;
  @top-left { content: "We Extend (we) · IDEA"; font: 8pt "Lato"; color: #6b7a90; }
  @top-right { content: "__VERSION__"; font: 8pt "Lato"; color: #6b7a90; }
  @bottom-center { content: counter(page); font: 8pt "Lato"; color: #6b7a90; }
}
@page :first { margin: 0; @top-left { content: none; } @top-right { content: none; } @bottom-center { content: none; } }
html { font-family: "Lato", "DejaVu Sans", sans-serif; font-size: 10.2pt; color: #1d2733; line-height: 1.45; }
body { margin: 0; hyphens: auto; hyphenate-character: "-"; hyphenate-limit-chars: 6 3 3; }
.cover { height: 297mm; padding: 34mm 24mm 22mm 24mm; box-sizing: border-box;
  background: linear-gradient(150deg, #0d2a4a 0%, #123f63 55%, #1f5f7a 100%); color: #fff; page-break-after: always; }
.cover .kicker { font-size: 9pt; letter-spacing: .22em; text-transform: uppercase; color: #9fd3e6; }
.cover h1 { color: #fff; font-size: 40pt; line-height: 1.02; margin: 12mm 0 4mm; font-weight: 800; letter-spacing: -.02em; }
.cover .sub { font-size: 15pt; color: #d9eef6; margin: 0 0 8mm; }
.cover .line { width: 44mm; height: 2.2mm; background: #f2a65a; margin: 0 0 12mm; }
.cover .lead { font-size: 12pt; line-height: 1.5; color: #e8f4f8; max-width: 145mm; }
.cover .meta { position: absolute; bottom: 22mm; left: 24mm; right: 24mm; display: flex; gap: 10mm;
  border-top: 1px solid rgba(255,255,255,.35); padding-top: 5mm; font-size: 9pt; color: #cfe6ef; }
.cover .meta b { color: #fff; font-weight: 700; }
.toc { display: block; page-break-after: always; break-after: page; margin-top: 4mm; }
.toc h2 { font-size: 20pt; color: #0d2a4a; border: 0; margin: 0 0 6mm; }
.toc h2 { font-size: 20pt; color: #0d2a4a; border: 0; margin: 0 0 6mm; }
.toc ul { list-style: none; padding-left: 0; margin: 0; }
.toc ul ul { padding-left: 7mm; margin-top: 1mm; }
.toc li { margin: 1.7mm 0; font-size: 10pt; }
.toc a { color: #1d2733; text-decoration: none; }
.toc a::after { content: " " target-counter(attr(href), page); color: #6b7a90; }
h1, h2, h3, h4 { color: #0d2a4a; font-weight: 800; line-height: 1.15; }
h1 { font-size: 21pt; margin: 0 0 6mm; padding-bottom: 2.5mm; border-bottom: 2px solid #f2a65a; page-break-before: always; }
h1:first-of-type { page-break-before: auto; }
h2 { font-size: 14pt; margin: 8mm 0 3mm; }
h3 { font-size: 11.5pt; margin: 5mm 0 2mm; color: #123f63; }
p { margin: 0 0 3mm; text-align: left; }
ul, ol { margin: 0 0 3mm 5mm; padding-left: 5mm; }
li { margin: 1.2mm 0; }
a { color: #0b5f8a; text-decoration: none; }
strong { color: #0d2a4a; }
blockquote { margin: 5mm 0; padding: 4mm 5mm; background: #eef6fa; border-left: 3.5mm solid #1f5f7a; color: #17384d; }
blockquote p { margin: 0; }
code { font-family: "DejaVu Sans Mono", monospace; font-size: 8.8pt; background: #eef2f6; padding: 0 .6mm; hyphens: manual; }
pre { background: #0d2a4a; color: #e9f4f8; padding: 4mm 5mm; line-height: 1.35; overflow: hidden;
  font-family: "DejaVu Sans Mono", monospace; font-size: 8.4pt; margin: 4mm 0 5mm; hyphens: manual; }
pre code { background: transparent; color: inherit; padding: 0; }
table { width: 100%; border-collapse: collapse; margin: 4mm 0 6mm; font-size: 8.7pt; page-break-inside: auto; border: 0.5pt solid #b9ceda; }
thead { display: table-header-group; }
tr { page-break-inside: avoid; }
th { background: #e8f1f6; color: #0d2a4a; text-align: left; font-weight: 800; padding: 2mm 2.2mm; border: 0.5pt solid #b9ceda; }
td { padding: 1.8mm 2.2mm; border: 0.5pt solid #b9ceda; vertical-align: top; }
table.wide { font-size: 8pt; }
table.wide th { padding: 1.6mm 1.7mm; }
table.wide td { padding: 1.4mm 1.7mm; }
table.wide th, table.wide td { overflow-wrap: anywhere; }
table.wide th code, table.wide td code { font-size: 7.8pt; word-break: break-all; }
tbody tr:nth-child(even) td { background: #f7fafc; }
hr { border: 0; border-top: 1px solid #dce6ec; margin: 6mm 0; }
"""


def run(cmd, **kw):
    p = subprocess.run(cmd, capture_output=True, text=True, **kw)
    if p.returncode != 0:
        sys.stderr.write(p.stdout + p.stderr)
        raise SystemExit(f"command failed: {' '.join(cmd)}")
    return p.stdout


def mark_wide_tables(html_text):
    """Tag wide tables so that code cells may break inside long tokens.

    Tables with 5+ columns, or any table with code tokens longer than 24
    characters, overflow the page width when cells hold unbreakable tokens
    (WeasyPrint 62 does not break them even at 3 columns); the `wide` class
    enables break opportunities for them in the PDF CSS.
    """

    def repl(m):
        table = m.group(0)
        ncols = len(re.findall(r"<col\b", table))
        if not ncols:
            ncols = len(re.findall(r"<th[ >]", table))
        tokens = re.findall(r"<code[^>]*>(.*?)</code>", table, re.S)
        longest = max((len(html.unescape(re.sub(r"<[^>]+>", "", t)))
                       for t in tokens), default=0)
        if ncols >= 5 or longest > 24:
            table = table.replace("<table", '<table class="wide"', 1)
        return table

    return re.sub(r"<table\b.*?</table>", repl, html_text, flags=re.S)


def register_ru_hyphenation(root):
    """Register the bundled Russian hyphenation dictionary with Pyphen.

    WeasyPrint hyphenates with Pyphen dictionaries; the repository ships
    `tools/hyphen/hyph_ru_RU.dic` (LPPL-1.2, see `tools/hyphen/README.md`)
    and `WE_HYPHEN_RU_DIC` can point to another file. Without a Russian
    dictionary WeasyPrint simply does not hyphenate Russian words (the
    `overflow-wrap: anywhere` fallback keeps tables inside the page).
    Returns the dictionary path or an empty string.
    """
    try:
        from pathlib import Path
        import pyphen
    except Exception:
        return ""
    if "ru_RU" in pyphen.LANGUAGES:
        return "system"
    candidates = [os.environ.get("WE_HYPHEN_RU_DIC", ""),
                  os.path.join(root, "tools", "hyphen", "hyph_ru_RU.dic")]
    for cand in candidates:
        if cand and os.path.isfile(cand):
            path = Path(cand)
            pyphen.LANGUAGES["ru_RU"] = path
            pyphen.LANGUAGES["ru"] = path
            pyphen.LANGUAGES_LOWERCASE["ru_ru"] = "ru_RU"
            pyphen.LANGUAGES_LOWERCASE["ru"] = "ru_RU"
            return cand
    return ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--profile", choices=("features", "idea", "report"),
                    default="features")
    ap.add_argument("--src", default=None)
    ap.add_argument("--out", default=None)
    ap.add_argument("--weasyprint", default=os.environ.get("WEASYPRINT", "weasyprint"))
    ap.add_argument("--chromium", default=os.environ.get("CHROMIUM", ""))
    args = ap.parse_args()
    if args.profile == "idea":
        args.src = args.src or "IDEA.md"
        args.out = args.out or "IDEA.pdf"
    elif args.profile == "report":
        args.src = args.src or "doc/ai/research/0018.final-report.md"
        args.out = args.out or "doc/ai/research/0018.final-report.pdf"
    else:
        args.src = args.src or "FEATURES.md"
        args.out = args.out or "FEATURES.pdf"
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    src = os.path.join(root, args.src)
    out = os.path.join(root, args.out)
    ai_rnd = os.environ.get("AI_RND", os.path.expanduser("ai-rnd"))
    checker = os.path.join(ai_rnd, "tools/check-md-lists.py")
    if os.path.isfile(checker):
        run([sys.executable, checker, "--check", src])
    text = open(src, encoding="utf-8").read()
    import re
    ver_path = os.path.join(root, "VERSION.txt")
    if not os.path.isfile(ver_path):
        raise SystemExit("VERSION.txt is missing")
    version = open(ver_path, encoding="utf-8").read().strip()
    mver = re.search(r"^\|\s*Версия\s*\|\s*([^|]+?)\s*\|", text, re.M)
    idea_ver = mver.group(1).strip() if mver else ""
    if idea_ver != version:
        raise SystemExit(
            f"IDEA.md version ({idea_ver or 'missing'}) does not match "
            f"VERSION.txt ({version})")
    mdate = re.search(r"^\|\s*Дата\s*\|\s*([0-9]{4}-[0-9]{2}-[0-9]{2})\s*\|", text, re.M)
    doc_date = mdate.group(1) if mdate else ""
    css = CSS.replace("__VERSION__", version)
    idea_profile = args.profile == "idea"
    report_profile = args.profile == "report"
    marker = ""
    if idea_profile:
        digest = hashlib.sha256(text.encode("utf-8")).hexdigest()
        marker = f"IDEA-SHA256:{digest}"
        css = css.replace("We Extend (we) · IDEA",
                          "We Extend (we) · IDEA")
        css += ("\n.cover .stamp { position: absolute; bottom: 9mm;"
                " left: 24mm; right: 24mm; font-size: 6pt; color: #cfe6ef;"
                " word-break: break-all; hyphens: manual; }\n")
    if report_profile:
        digest = hashlib.sha256(text.encode("utf-8")).hexdigest()
        marker = f"REPORT-SHA256:{digest}"
        css += ("\n.cover .stamp { position: absolute; bottom: 9mm;"
                " left: 24mm; right: 24mm; font-size: 6pt; color: #cfe6ef;"
                " word-break: break-all; hyphens: manual; }\n")
    if not idea_profile and not report_profile:
        digest = hashlib.sha256(text.encode("utf-8")).hexdigest()
        marker = f"FEATURES-SHA256:{digest}"
        css += ("\n.cover .stamp { position: absolute; bottom: 9mm;"
                " left: 24mm; right: 24mm; font-size: 6pt; color: #cfe6ef;"
                " word-break: break-all; hyphens: manual; }\n")
    lines = text.splitlines()
    title = "We Extend (we)"
    if lines and lines[0].startswith("# "):
        title = lines[0][2:].strip()
        lines = lines[1:]
    body_md = "\n".join(lines).lstrip("\n")
    # Choose the best available PDF engine: WeasyPrint (CLI/module),
    # Chromium (full CSS in headless print), LibreOffice (simple fallback).
    engine = ""
    wp = args.weasyprint
    # Prefer the in-process WeasyPrint module: it lets the bundle register
    # the Russian Pyphen dictionary (register_ru_hyphenation) before the
    # layout runs; the CLI binary is the fallback when the module is absent.
    probe = subprocess.run([sys.executable, "-c", "import weasyprint"],
                           capture_output=True)
    if probe.returncode == 0:
        engine = "pyweasy"
    elif os.path.isfile(wp) or shutil.which(wp):
        engine = "weasy"
    chromium = args.chromium or ""
    if not engine:
        for cand in (chromium, "chromium", "chromium-browser",
                     "google-chrome", "google-chrome-stable", "chrome"):
            if not cand:
                continue
            if os.path.isfile(cand) or shutil.which(cand):
                chromium = cand
                engine = "chromium"
                break
    soffice = shutil.which("libreoffice") or shutil.which("soffice")
    if not engine:
        if soffice:
            engine = "libreoffice"
        else:
            raise SystemExit("need WeasyPrint, Chromium or LibreOffice")
    if engine == "chromium":
        css += ("\nhtml, body, .cover, table th, table td {"
                " -webkit-print-color-adjust: exact;"
                " print-color-adjust: exact; }\n")
    if engine == "libreoffice":
        # LibreOffice HTML import ignores gradients, flex, absolute layout,
        # @page margin boxes and page-break rules in complex CSS: use a
        # simple high-contrast profile instead of white-on-white cover.
        css = r"""
@page { size: A4; margin: 18mm 16mm 18mm 16mm; }
html { font-family: "DejaVu Sans", sans-serif; font-size: 10.5pt;
  color: #1d2733; line-height: 1.42; }
h1, h2, h3, h4 { color: #0d2a4a; font-weight: bold; }
h1 { font-size: 20pt; border-bottom: 2px solid #f2a65a; margin: 0 0 6mm; }
h2 { font-size: 14pt; margin: 7mm 0 3mm; }
h3 { font-size: 11.5pt; margin: 5mm 0 2mm; color: #123f63; }
p { margin: 0 0 3mm; }
ul, ol { margin: 0 0 3mm 5mm; padding-left: 5mm; }
table { width: 100%; border-collapse: collapse; margin: 4mm 0 6mm; }
th, td { border: 0.5pt solid #b9ceda; padding: 1.8mm 2.2mm;
  vertical-align: top; font-size: 9pt; }
p, li, th, td { hyphens: auto; }
th { background-color: #e8f1f6; color: #0d2a4a; text-align: left; }
a { color: #0b5f8a; text-decoration: none; }
code { font-family: "DejaVu Sans Mono", monospace; font-size: 8.8pt; }
pre { background-color: #eef2f6; padding: 4mm 5mm; line-height: 1.35;
  font-family: "DejaVu Sans Mono", monospace; font-size: 8.4pt; }
.cover { border: 2px solid #0d2a4a; padding: 14mm; margin: 0 0 8mm;
  page-break-after: always; break-after: page; }
.cover .kicker { font-size: 9pt; color: #123f63; text-transform: uppercase; }
.cover h1 { color: #0d2a4a; font-size: 28pt; border: 0; margin: 8mm 0 3mm; }
.cover .sub { font-size: 14pt; color: #123f63; margin: 0 0 6mm; }
.cover .line { display: none; }
.cover .lead { font-size: 11pt; margin: 0 0 8mm; }
.cover .meta { display: block; }
.cover .meta div { margin: 1.5mm 0; font-size: 9pt; }
.cover .stamp { font-size: 6pt; color: #6b7a90; word-break: break-all; hyphens: manual; }
.toc { page-break-after: always; break-after: page; }
.toc ul { list-style: none; padding-left: 0; }
.toc ul ul { padding-left: 7mm; }
"""
        css = css.replace("__VERSION__", version)
    base = ("idea" if idea_profile else
            "report" if report_profile else "features")
    page_title = (html.escape(title) if (idea_profile or report_profile)
                  else f"{html.escape(title)} — возможности и доказательства")
    kicker = (f"WE EXTEND (WE) · IDEA · {version}" if idea_profile else
              f"WE EXTEND (WE) · ОТЧЁТ ИССЛЕДОВАНИЯ · {version}"
              if report_profile else f"WE EXTEND (WE) · {version}")
    subtitle = ("Замысел лёгкого ИИ-агента на Go" if idea_profile else
                "Итоговый отчёт исследования" if report_profile else
                "Возможности, доказательства и границы")
    lead = ("Лёгкий ИИ-агент на Go, вдохновлённый pi: принципы, обязательные\n"
            "  подходы, оценка эффективности и границы проекта we." if idea_profile else
            "Корпус ошибок, классификация, методы и Go-скилы."
            if report_profile else
            "Спецификация, процесс и доказательства для совместной\n"
            "  работы человека и ИИ-агента: что делаем, чем подтверждаем,"
            " где границы.")
    stamp = (f'\n  <div class="stamp">{html.escape(marker)}</div>'
             if marker else "")
    with tempfile.TemporaryDirectory() as tmp:
        md = os.path.join(tmp, "body.md")
        open(md, "w", encoding="utf-8").write(body_md)
        tpl = os.path.join(tmp, "tpl.html")
        open(tpl, "w", encoding="utf-8").write(
            "<!doctype html><html><head><meta charset=\"utf-8\"></head>"
            "<body><div class=\"toc\"><h2>Содержание</h2>$toc$</div>\n$body$</body></html>")
        full = run(["pandoc", md, "-f", "markdown", "-t", "html5",
                    "--toc", "--toc-depth=2", "--wrap=none", "--standalone",
                    "--template", tpl, "--metadata", "lang=ru"])
        m = re.search(r"<body>(.*)</body>", full, re.S)
        body = m.group(1) if m else full
        if args.profile == "features":
            # Resolve repository links before rendering the temporary HTML.
            # Keep the table of contents and other fragment links in the PDF.
            from urllib.parse import urljoin
            base_url = "https://github.com/azorg/we/blob/develop/"
            body = re.sub(r'(<a\b[^>]*?\bhref=")([^"#][^"]*)"',
                          lambda m: m[1] + urljoin(base_url, m[2]) + '"', body)
        body = mark_wide_tables(body)
        doc = f"""<!doctype html><html lang="ru"><head><meta charset="utf-8">
<title>{page_title}</title>
<style>{css}</style></head><body>
<section class="cover">
  <div class="kicker">{kicker}</div>
  <h1>{html.escape(title)}</h1>
  <div class="sub">{subtitle}</div>
  <div class="line"></div>
  <div class="lead">{lead}</div>
  <div class="meta"><div><b>Версия</b><br>{version}</div>
  <div><b>Дата</b><br>{doc_date}</div><div><b>Лицензия</b><br>MIT</div>
  <div><b>Среда</b><br>Linux · bash · git · Go</div></div>{stamp}
</section>
{body}
</body></html>"""
        html_path = os.path.join(tmp, base + ".html")
        open(html_path, "w", encoding="utf-8").write(doc)
        if engine == "weasy":
            run([wp, "--quiet", html_path, out])
        elif engine == "pyweasy":
            dict_path = register_ru_hyphenation(root)
            if not dict_path:
                sys.stderr.write("hyphenation: ru dictionary not found; "
                                 "Russian words are not hyphenated\n")
            import weasyprint as weasy_mod
            weasy_mod.HTML(filename=html_path).write_pdf(out)
        elif engine == "chromium":
            profile = os.path.join(tmp, "chromium-profile")
            cmd = [chromium, "--headless", "--no-sandbox", "--disable-gpu",
                   "--no-pdf-header-footer", "--virtual-time-budget=5000",
                   "--user-data-dir=" + profile,
                   "--print-to-pdf=" + out, "file://" + html_path]
            proc = subprocess.run(cmd, capture_output=True, text=True,
                                  timeout=120)
            if proc.returncode != 0 or not os.path.isfile(out):
                sys.stderr.write(proc.stdout + proc.stderr)
                raise SystemExit("chromium print-to-pdf failed")
        else:
            run([soffice, "--headless", "--convert-to", "pdf",
                 "--outdir", tmp, html_path])
            produced = os.path.join(tmp, base + ".pdf")
            shutil.copyfile(produced, out)
    if not os.path.isfile(out) or os.path.getsize(out) == 0:
        raise SystemExit("PDF not created")
    label = ("idea-pdf" if idea_profile else
             "report-pdf" if report_profile else "features-pdf")
    print(f"{label}: {args.out} ({os.path.getsize(out)} bytes)")


if __name__ == "__main__":
    main()
