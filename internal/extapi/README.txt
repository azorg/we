package extapi // import "github.com/azorg/we/internal/extapi"

Package extapi extracts extension API symbols and lifecycle event names from
runtime sources so documentation and skills can be checked for drift.

FUNCTIONS

func Events(root string) ([]string, error)
    Events returns sorted extension event and hook names extracted from core and
    extension sources under root.

func ExtractLuaSymbols(text string) []string
    ExtractLuaSymbols extracts global functions, we.* module fields and table
    methods from Go source text. It recognizes L.SetGlobal, setLuaFields and
    RawSetString registrations, including modules attached with we.RawSetString
    and methods registered inside helper table constructors.

func LuaSymbols(root string) ([]string, error)
    LuaSymbols returns the sorted public Lua API symbol names declared in
    pkg/ext/*.go under root.

