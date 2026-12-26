Command luaskill verifies that the Lua extension authoring skill matches the
current public Lua API symbols and lifecycle events extracted from source.
The gate fails when an API symbol or event is added, removed or renamed without
updating .agents/skills/we-ext-lua/SKILL.md.
