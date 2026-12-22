# Oracle fixtures (`testdata/oracle.json`)

Reference renders generated from pi 1.10.0's bundled `lovely-mermaid` 0.3.3
(Apache-2.0, `~/.pi/agent/install/releases/1.10.0/node_modules/lovely-mermaid/dist/index.js`,
resolved 2026-12-22). Each entry stores `src`, `kind`, `plain`, `styled`,
`width` and `warnings`; `TestOracleFixtures` compares `pkg/mermaid.Render`
(and `SourceBox` for `box: true` entries) against them, including styled spans,
author classes and link targets.

The fixture set covers all nine families, warnings and truncation paths,
frontmatter titles, unicode/emoji widths, SourceBox framing and seeded random
flowchart/sequence/class/ER diagrams. Regenerate when the upstream reference
changes by running the equivalent generator with Node:

```js
import { render, diagramKind, sourceBox } from "<lovely-mermaid>/dist/index.js";
// for each source: { src, kind: diagramKind(src), plain, styled, width, warnings }
```

The Go port keeps upstream behavior; any diff is a porting bug.
