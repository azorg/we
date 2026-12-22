package luadoc // import "github.com/azorg/we/internal/luadoc"

Package luadoc builds deterministic extension documentation from Lua annotations
and the directory overview without executing extension code.

FUNCTIONS

func Generate(dir string, check bool) error
    Generate writes the two directory READMEs, or compares them without writing
    in check mode.

