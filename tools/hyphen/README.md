# Russian hyphenation dictionary (PDF build)

`hyph_ru_RU.dic` — the Russian hyphenation dictionary used by
`tools/build_idea_pdf.py` to hyphenate long Russian words inside narrow
PDF table columns and body text (WeasyPrint `hyphens: auto` via Pyphen).

Provenance: Debian package `hyphen-ru` (`20030310-1.2`, upstream
`ruhyphal` by Alexander I. Lebedev,
<http://scon155.phys.msu.su/~swan/hyphenation.html>), file copied
unmodified from `/usr/share/hyphen/hyph_ru_RU.dic`.

License: LPPL-1.2 (Copyright 1999-2003 Alexander I. Lebedev); the full
license text is in `LICENSE` next to this file. Recorded in
`doc/ai/quality/PROVENANCE.md`.

The build tool registers the dictionary with Pyphen in-process; an
explicit path can be supplied with `WE_HYPHEN_RU_DIC=<file>` (for example
when the system package `hyphen-ru` already provides one). Without the
dictionary the PDF is still built: long words wrap without hyphenation
(`overflow-wrap: anywhere` in wide tables), the right-margin gate
`scripts/check-scaffold.sh` stays green.
