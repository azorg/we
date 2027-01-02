# File: "fixtures.py"
"""Small reviewed sources and independent anchors for the shipped language matrix."""

from dataclasses import dataclass

# One legal source form per manifest language; each declared suffix gets unique names.
# The second occurrence on a comment or body line makes literal refs nontrivial.
TEMPLATES = {
    'bash': ('{name}() {{ :; }}\n# {name}\n', 'func'),
    'c': ('int {name}(void) {{ return 1; }}\n// {name}\n', 'func'),
    'cpp': ('inline int {name}() {{ return 1; }}\n// {name}\n', 'func'),
    'c-family': ('#define {name} 1\n/* {name} */\n', 'macro'),
    'csharp': ('public class {name} {{}}\n// {name}\n', 'class'),
    'go': ('package fixture\n\nfunc {name}() {{}}\n// {name}\n', 'func'),
    'js': ('function {name}() {{ return 1; }}\n// {name}\n', 'func'),
    'ts': ('function {name}(): number {{ return 1; }}\n// {name}\n', 'func'),
    'kotlin': ('fun {name}(): Int = 1\n// {name}\n', 'func'),
    'lua': ('function {name}() return 1 end\n-- {name}\n', 'func'),
    'python': ('def {name}():\n    return 1\n# {name}\n', 'func'),
    'rust': ('pub fn {name}() {{}}\n// {name}\n', 'func'),
    'markdown': ('# {name}\n\nUse {name} here.\n', 'doc'),
    'txt': ('{name}\nUse {name} here.\n', 'doc'),
    'man': ('.TH {name} {suffix}\n.SH NAME\n{name} - matrix fixture\n', 'doc'),
}


@dataclass(frozen=True)
class Fixture:
    provider: str
    language: str
    suffix: str
    renamed: bool = False

    @property
    def path(self):
        prefix = 'moved' if self.renamed else 'sample'
        return f'{prefix}/{self.language}/{self.suffix}/entry.{self.suffix}'

    def name(self, new=False):
        # Use letters and digits only, with no substring overlap between fixtures.
        marker = 'New' if new else 'Old'
        token = self.suffix.replace('+', 'Plus')
        return f'Matrix{marker}{self.language.replace("-", "").title()}{token}End'

    def source(self, new=False):
        if self.suffix == 'pyi':
            return f'def {self.name(new)}() -> int: ...\n# {self.name(new)}\n'
        return TEMPLATES[self.language][0].format(name=self.name(new), suffix=self.suffix)

    def anchor(self, new=False):
        kind = TEMPLATES[self.language][1]
        name = f'.TH {self.name(new)} {self.suffix}' if self.language == 'man' else self.name(new)
        start = 3 if self.language == 'go' else 1
        end = (len(self.source().splitlines()) if kind == 'doc' else
               2 if self.language == 'python' and self.suffix == 'py' else start)
        return self.path, self.language, self.provider, kind, name, start, end

    def refs(self, new=False):
        return [(self.path, self.language, self.provider, 'ref', self.name(new), n, n)
                for n, line in enumerate(self.source(new).splitlines(), 1) if self.name(new) in line]

# EOF: "fixtures.py"
