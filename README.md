# We Extend (`we`)

Лёгкий локальный ИИ-агент на Go, вдохновлённый pi: один статический
бинарник, простая конфигурация YAML/JSON, привычные команды, расширения
(prompt/MCP/skill, Go, Lua, Python), облачные и локальные LLM, CLI и TUI с
паритетом, документация RU/EN.

- Замысел: [`IDEA.md`](IDEA.md) ([PDF](IDEA.pdf))
- Правила агента: [`AGENTS.md`](AGENTS.md)
- Стандарт кода: [`CODING-STANDARD.md`](CODING-STANDARD.md)
- Спецификация: [`doc/SPEC/README.md`](doc/SPEC/README.md) (ядро — следующий шаг)
- Состояние: [`doc/ai/STATE.md`](doc/ai/STATE.md)
- English: [`README.en.md`](README.en.md)
- Лицензия: [`LICENSE`](LICENSE) (MIT)

## Стадия

Каркас и IDEA (0.0.1). Нормативная SPEC и Go-код — следующие шаги; до этого
`make check` проверяет каркас, ссылки и отпечаток IDEA.pdf.

## Команды

```bash
make brief       # сводка состояния
make check       # проверки каркаса (L0/L1)
make idea-pdf    # IDEA.md -> IDEA.pdf
make hooks       # git-хуки формата коммита
```
