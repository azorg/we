#!/usr/bin/env python3
"""Гейт реестра уроков (REGULATION §8.1–§8.2).

Урок — не дефект, а запрос на изменение на основе отмеченного факта:
наблюдение (пилот, аудит, эксплуатация) → причина → правило → мера
(что изменено/изменяется) → проверка. Карточки — отдельные файлы
`doc/ai/lessons/NNNN.<slug>.md` (4 цифры 0000..9999, затем 10001+;
номер 10000 не используется; ID `LESSON-NNNN` совпадает с номером
файла). Реестр `doc/ai/lessons/README.md` — сводка и индекс между
маркерами `LESSONS-SUMMARY` и `LESSONS-INDEX`; они генерируются
`lessons_check.py --update` и руками не правятся (расхождение — LN-05).

Использование:
  python3 tools/lessons_check.py [--check] [--update] [--brief]
                                 [--self-test] [--root PATH]
                                 [--today YYYY-MM-DD]

Коды находок:
  LN-01 имя/номер/заголовок/префикс (в т.ч. номер 10000)
  LN-02 поле, статус, класс или дата
  LN-03 нет условного поля по статусу (Где применено/Проверка/Решение)
  LN-04 дубль номера/ID
  LN-05 нет README, маркеров, устаревшая сводка или индекс

Выход: 0 — чисто/SKIP, 1 — находки, 2 — ошибка.
"""
import argparse
import datetime as dt
import os
import re
import shutil
import sys
import tempfile

ACTIVE = ("ОТКРЫТ", "В РАБОТЕ")
CLOSED = ("ВНЕСЁН", "ОТКЛОНЁН", "УСТАРЕЛ")
STATUSES = ACTIVE + CLOSED
CLASSES = ("процесс", "код", "гейт", "документ", "тест", "эксплуатация")

BEGIN = "<!-- LESSONS-SUMMARY:BEGIN -->"
END = "<!-- LESSONS-SUMMARY:END -->"
INDEX_BEGIN = "<!-- LESSONS-INDEX:BEGIN -->"
INDEX_END = "<!-- LESSONS-INDEX:END -->"
SKIP_FILES = ("README.md",)

DIR_REL = os.path.join("doc", "ai", "lessons")
README_REL = os.path.join(DIR_REL, "README.md")
DATE_RE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
FILE_RE = re.compile(r"^(\d{4}|\d{5})\.([a-z0-9][a-z0-9._-]*)\.md$")
TITLE_RE = re.compile(
    r"^#\s+УРОК\s+(LESSON-\d{4,5})(?:\s*:\s*(.+))?$")
STATUS_RE = re.compile(
    r"^(" + "|".join(sorted(STATUSES, key=len, reverse=True)) +
    r")\s+(\d{4}-\d{2}-\d{2})$")
FIELD_RE = re.compile(r"^-\s*([^:]+?):\s*(.*)$")

COMMON_FIELDS = ("Дата", "Источник", "Класс", "Наблюдение", "Урок",
                 "Запрос на изменение", "Мера", "Обновлено")
REQUIRED = {
    "В РАБОТЕ": ("Мера",),
    "ВНЕСЁН": ("Где применено", "Проверка"),
    "ОТКЛОНЁН": ("Решение",),
}


def parse_date(value):
    if not DATE_RE.match(value or ""):
        return None
    try:
        return dt.date.fromisoformat(value)
    except ValueError:
        return None


def valid_number(num):
    if len(num) == 4:
        return True
    return len(num) == 5 and int(num) >= 10001


def parse_fields(lines):
    fields = {}
    last = None
    for line in lines:
        m = FIELD_RE.match(line.rstrip())
        if m:
            key, val = m.group(1).strip(), m.group(2).strip()
            if key in fields:
                fields[key] = (fields[key] + " " + val).strip()
            else:
                fields[key] = val
            last = key
        elif line.strip() and line[:1] in (" ", "\t") and last:
            fields[last] = (fields[last] + " " + line.strip()).strip()
        elif line.strip() and line.lstrip().startswith("#"):
            break
    return fields


def read_text(path):
    with open(path, encoding="utf-8") as fh:
        return fh.read()


def scan(root):
    directory = os.path.join(root, DIR_REL)
    if not os.path.isdir(directory):
        return [], [], False
    findings = []
    entries = []
    seen = {}
    for name in sorted(os.listdir(directory)):
        path = os.path.join(directory, name)
        if not os.path.isfile(path) or not name.endswith(".md"):
            continue
        if name in SKIP_FILES:
            continue
        m = FILE_RE.match(name)
        if not m:
            findings.append(("LN-01", f"{name}: имя NNNN.<slug>.md"))
            continue
        num = m.group(1)
        if not valid_number(num):
            findings.append(("LN-01", f"{name}: номер {num} вне схемы"))
            continue
        lines = read_text(path).splitlines()
        first = next((ln for ln in lines if ln.strip()), "")
        tm = TITLE_RE.match(first.strip())
        if not tm:
            findings.append((
                "LN-01", f"{name}: заголовок '# УРОК LESSON-NNNN: ...'"))
            continue
        lid = tm.group(1)
        inum = lid.split("-", 1)[1]
        if inum != num:
            findings.append(("LN-01", f"{name}: номер файла {num} != {lid}"))
        if lid in seen:
            findings.append(("LN-04", f"{lid}: дубль ID"))
        seen[lid] = name
        fields = parse_fields(lines[1:])
        entries.append({"id": lid, "file": name, "fields": fields})
    return entries, findings, True


def validate(entry, today):
    lid, fields = entry["id"], entry["fields"]
    bad = []
    if fields.get("Номер", "").strip() != lid:
        bad.append((lid, "Номер", fields.get("Номер", "") or "empty"))
    raw = fields.get("Статус", "")
    m = STATUS_RE.match(raw)
    status = m.group(1) if m else ""
    if not m or parse_date(m.group(2)) is None:
        bad.append((lid, "Статус", raw or "empty"))
    if parse_date(fields.get("Дата", "")) is None:
        bad.append((lid, "Дата", fields.get("Дата", "") or "empty"))
    if parse_date(fields.get("Обновлено", "")) is None:
        bad.append((lid, "Обновлено", fields.get("Обновлено", "") or "empty"))
    cls = fields.get("Класс", "").strip()
    if cls not in CLASSES:
        bad.append((lid, "Класс", cls or "empty"))
    for name in COMMON_FIELDS:
        val = fields.get(name, "").strip()
        if not val or val.startswith("<") or val in ("—", "-"):
            bad.append((lid, name, "empty" if not val else val))
    entry["status"] = status
    return bad


def validate_conditional(entry):
    lid, fields = entry["id"], entry["fields"]
    bad = []
    for name in REQUIRED.get(entry.get("status", ""), ()):
        val = fields.get(name, "").strip()
        if not val or val.startswith("<") or val in ("—", "-"):
            bad.append((lid, name, "empty" if not val else val))
    return bad


def summary(entries):
    counts = {s: 0 for s in STATUSES}
    active = []
    for entry in entries:
        status = entry.get("status", "")
        if status in counts:
            counts[status] += 1
        if status in ACTIVE:
            active.append(entry)
    active.sort(key=lambda e: int(e["id"].split("-", 1)[1]))
    ids = ", ".join(e["id"] for e in active) if active else "нет"
    lines = [
        f"Активные: {len(active)} (ОТКРЫТ {counts['ОТКРЫТ']}, "
        f"В РАБОТЕ {counts['В РАБОТЕ']})",
        f"Закрытые: {sum(counts[s] for s in CLOSED)} "
        f"(ВНЕСЁН {counts['ВНЕСЁН']}, ОТКЛОНЁН {counts['ОТКЛОНЁН']}, "
        f"УСТАРЕЛ {counts['УСТАРЕЛ']})",
        f"Открытые (номер): {ids}",
    ]
    return "\n".join(lines), active


def index_table(entries):
    if not entries:
        return "Карточек нет."
    rows = ["| ID | Файл | Класс | Статус |",
            "|---|---|---|---|"]
    for entry in sorted(entries, key=lambda e: int(e["id"].split("-", 1)[1])):
        f = entry["fields"]
        status = re.sub(r"\s+\d{4}-\d{2}-\d{2}$", "",
                        f.get("Статус", "")).replace("|", "/")
        cls = f.get("Класс", "").replace("|", "/")
        rows.append(
            f"| `{entry['id']}` | [{entry['file'][:4]}]({entry['file']}) "
            f"| {cls} | {status} |")
    return "\n".join(rows)


def extract_block(text, begin, end):
    if begin not in text or end not in text:
        return None
    part = text.split(begin, 1)[1]
    if end not in part:
        return None
    return part.split(end, 1)[0].strip("\n")


def replace_block(text, begin, end, body):
    if begin in text and end in text:
        before = text.split(begin, 1)[0]
        after = text.split(end, 1)[1]
        return f"{before}{begin}\n{body}\n{end}{after}"
    return text.rstrip("\n") + f"\n\n{begin}\n{body}\n{end}\n"


def check(root, today, update=False):
    entries, findings, present = scan(root)
    if not present:
        return [], [], False
    for entry in entries:
        for lid, field, why in validate(entry, today):
            findings.append(("LN-02", f"{lid}: {field}: {why}"))
        for lid, field, why in validate_conditional(entry):
            findings.append(("LN-03", f"{lid}: {field}: {why}"))
    text = summary(entries)[0]
    table = index_table(entries)
    path = os.path.join(root, README_REL)
    if not os.path.isfile(path):
        if not update:
            findings.append(("LN-05", "нет doc/ai/lessons/README.md"))
            return [f"{c}: {m}" for c, m in findings], entries, True
        src = os.path.join(
            os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
            "templates", "lessons-README.md")
        os.makedirs(os.path.dirname(path), exist_ok=True)
        if os.path.isfile(src):
            shutil.copyfile(src, path)
        else:
            with open(path, "w", encoding="utf-8") as fh:
                fh.write("# УРОКИ — РЕЕСТР\n\n" + BEGIN + "\n" + END +
                         "\n\n" + INDEX_BEGIN + "\n" + INDEX_END + "\n")
    reg = read_text(path)
    has_summary = extract_block(reg, BEGIN, END) is not None
    has_index = extract_block(reg, INDEX_BEGIN, INDEX_END) is not None
    if not has_summary and not update:
        findings.append(("LN-05", "нет маркеров LESSONS-SUMMARY"))
    elif has_summary and extract_block(reg, BEGIN, END) != text \
            and not update:
        findings.append(("LN-05", "сводка устарела (--update)"))
    if not has_index and not update:
        findings.append(("LN-05", "нет маркеров LESSONS-INDEX"))
    elif has_index and extract_block(reg, INDEX_BEGIN, INDEX_END) != table \
            and not update:
        findings.append(("LN-05", "индекс устарел (--update)"))
    if update:
        new = replace_block(reg, BEGIN, END, text)
        new = replace_block(new, INDEX_BEGIN, INDEX_END, table)
        with open(path, "w", encoding="utf-8") as fh:
            fh.write(new)
    return [f"{c}: {m}" for c, m in findings], entries, True


def brief_line(root, today):
    entries, _findings, present = scan(root)
    if not present:
        return ""
    for entry in entries:
        validate(entry, today)
    _summary, active = summary(entries)
    if not active:
        return "Уроки: 0"
    return "Уроки: " + str(len(active)) + " [" + \
        " ".join(e["id"] for e in active) + "]"


def self_test():
    def put(base, name, text):
        os.makedirs(os.path.join(base, DIR_REL), exist_ok=True)
        with open(os.path.join(base, DIR_REL, name), "w",
                  encoding="utf-8") as fh:
            fh.write(text)

    today = dt.date(2026, 12, 27)
    good = ("# УРОК LESSON-0001: пример\n\n- Номер: LESSON-0001\n"
            "- Статус: ОТКРЫТ 2026-12-27\n- Дата: 2026-12-27\n"
            "- Источник: пилот\n- Класс: процесс\n"
            "- Наблюдение: факт\n- Урок: правило\n"
            "- Запрос на изменение: правка правила\n"
            "- Мера: правка правила\n- Обновлено: 2026-12-27\n")
    closed = good.replace("LESSON-0001", "LESSON-0002").replace(
        "ОТКРЫТ 2026-12-27", "ВНЕСЁН 2026-12-27") + \
        "- Где применено: REGULATION.md\n- Проверка: гейт\n"
    with tempfile.TemporaryDirectory() as tmp:
        findings, _entries, present = check(tmp, today)
        assert findings == [] and not present
        assert brief_line(tmp, today) == ""
        put(tmp, "0001.example.md", good)
        put(tmp, "0002.done.md", closed)
        findings, entries, _p = check(tmp, today)
        assert any("LN-05" in f for f in findings), findings
        check(tmp, today, update=True)
        findings, entries, _p = check(tmp, today)
        assert findings == [], findings
        line = brief_line(tmp, today)
        assert line == "Уроки: 1 [LESSON-0001]", line
        # LN-02: пустое поле и статус
        put(tmp, "0001.example.md", good.replace("- Урок: правило",
                                                  "- Урок:"))
        findings, _e, _p = check(tmp, today)
        assert any("LN-02" in f for f in findings), findings
        put(tmp, "0001.example.md", good.replace(
            "ОТКРЫТ 2026-12-27", "ПОТОМ 2026-12-27"))
        findings, _e, _p = check(tmp, today)
        assert any("LN-02" in f for f in findings), findings
        # LN-03: ВНЕСЁН без Где применено/Проверки
        put(tmp, "0001.example.md", good.replace(
            "ОТКРЫТ 2026-12-27", "ВНЕСЁН 2026-12-27"))
        check(tmp, today, update=True)
        findings, _e, _p = check(tmp, today)
        assert any("LN-03" in f for f in findings), findings
        check(tmp, today, update=True)
        # LN-01: неверный префикс и номер 10000
        put(tmp, "0001.example.md", good.replace("LESSON-0001", "LS-0001"))
        findings, _e, _p = check(tmp, today)
        assert any("LN-01" in f for f in findings), findings
        os.remove(os.path.join(tmp, DIR_REL, "0001.example.md"))
        put(tmp, "10000.bad.md", good.replace("LESSON-0001", "LESSON-10000"))
        findings, _e, _p = check(tmp, today)
        assert any("LN-01" in f for f in findings), findings
        os.remove(os.path.join(tmp, DIR_REL, "10000.bad.md"))
        # LN-04: дубль ID в разных файлах
        put(tmp, "0001.example.md", good)
        put(tmp, "0003.dup.md", good)
        findings, _e, _p = check(tmp, today)
        assert any("LN-04" in f for f in findings), findings
    print("lessons_check self-test: ok")


def main(argv=None):
    ap = argparse.ArgumentParser(description="Lessons registry gate")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--update", action="store_true")
    ap.add_argument("--brief", action="store_true")
    ap.add_argument("--self-test", action="store_true")
    ap.add_argument("--root", default=".")
    ap.add_argument("root_pos", nargs="?", default="")
    ap.add_argument("--today", default="")
    args = ap.parse_args(argv)
    if args.root_pos:
        args.root = args.root_pos
    if args.self_test:
        self_test()
        return 0
    today = parse_date(args.today) if args.today else \
        dt.datetime.now(dt.timezone.utc).date()
    if today is None:
        print("lessons_check: bad --today", file=sys.stderr)
        return 2
    if args.brief:
        print(brief_line(args.root, today))
        return 0
    findings, entries, present = check(args.root, today, update=args.update)
    if not present:
        print("lessons-check: SKIP (no doc/ai/lessons)")
        return 0
    for f in findings:
        print(f)
    _summary, active = summary(entries)
    print(f"lessons-check: active={len(active)}, findings={len(findings)}")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
