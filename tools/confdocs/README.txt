File: "main.go"

confdocs generates internal/config/docs_gen.go from Go doc comments of the
configuration structs (approach borrowed from cterm confdoc/genconf).

Usage:

    go run ./tools/confdocs -out internal/config/docs_gen.go
    go run ./tools/confdocs -check -out internal/config/docs_gen.go
