# File: "ref_solution.py"
"""Reference solutions for benchmark tasks (used to validate hidden tests).

Applies the intended fixes/features to fresh fixture copies and runs the
hidden verifiers; all tasks must PASS. Not part of the agent-facing flow.
"""

import json
import re
import shutil
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import hidden_tests as H  # noqa: E402

BASE = Path(__file__).resolve().parent.parent / "build" / "bench-fixtures"


def _fresh(name: str, dest: Path) -> Path:
    shutil.rmtree(dest, ignore_errors=True)
    shutil.copytree(BASE / name, dest)
    return dest


def solve_01(dest: Path) -> None:
    data = json.loads((Path(__file__).resolve().parent / "humaneval_1.json").read_text())
    code = data["prompt"] + """    out = []
    depth = 0
    cur = ""
    for ch in paren_string:
        if ch == ' ':
            continue
        cur += ch
        if ch == '(':
            depth += 1
        elif ch == ')':
            depth -= 1
            if depth == 0:
                out.append(cur)
                cur = ""
    return out
"""
    (dest / "solution.py").write_text(code)


def solve_03(dest: Path) -> None:
    p = dest / "statslib" / "core.py"
    src = p.read_text()
    src = src.replace(
        "    for v in vals:\n        total += v\n        out.append(total / len(vals))",
        "    for idx, v in enumerate(vals):\n"
        "        total += v\n"
        "        out.append(total / (idx + 1))",
    )
    src = src.replace(
        "return float(vals[mid - 1] + vals[mid]) / 2.0",
        "return (vals[mid - 1] + vals[mid]) / 2.0",
    )
    p.write_text(src)


def solve_04(dest: Path) -> None:
    (dest / "reportlib" / "csvio.py").write_text(
        '"""CSV export for sales records."""\n\n'
        "import csv\n"
        "from typing import List\n\n"
        "from .data import Record\n\n"
        'FIELDS = ["id", "date", "region", "product", "amount"]\n\n\n'
        "def to_csv(records: List[Record], path: str) -> None:\n"
        '    """Write records as CSV with header, preserving order."""\n'
        '    with open(path, "w", newline="", encoding="utf-8") as fh:\n'
        "        w = csv.writer(fh)\n"
        "        w.writerow(FIELDS)\n"
        "        for r in records:\n"
        '            w.writerow([r.id, r.date, r.region, r.product, f"{r.amount:.2f}"])\n'
    )
    init = dest / "reportlib" / "__init__.py"
    src = init.read_text()
    src = src.replace("from .table import", "from .csvio import to_csv\nfrom .table import")
    src = src.replace('__all__ = ["Record"', '__all__ = ["Record", "to_csv"')
    init.write_text(src)
    main = dest / "reportlib" / "__main__.py"
    src = main.read_text()
    src = src.replace(
        "from .table import format_table",
        "import sys\n\nfrom .csvio import to_csv\nfrom .data import load_sample\nfrom .table import format_table",
    )
    src = src.replace(
        "def main() -> None:\n    print(format_table(load_sample()))",
        "def main() -> None:\n"
        '    if "--csv" in sys.argv:\n'
        '        to_csv(load_sample(), sys.argv[sys.argv.index("--csv") + 1])\n'
        "    else:\n"
        "        print(format_table(load_sample()))",
    )
    main.write_text(src)
    (dest / "tests").mkdir(exist_ok=True)
    (dest / "tests" / "test_reportlib.py").write_text(
        "import unittest\n\n\n"
        "class T(unittest.TestCase):\n"
        "    def test_ok(self):\n"
        "        self.assertTrue(True)\n"
    )


def solve_05(dest: Path) -> None:
    (dest / "shoplib" / "money.py").write_text(
        '"""Shared currency formatting (single source of truth)."""\n\n'
        "from decimal import Decimal, ROUND_HALF_UP\n\n"
        'CURRENCY_SYMBOLS = {"USD": "$", "EUR": "\u20ac"}\n\n\n'
        "def format_money(amount: float, currency: str) -> str:\n"
        '    """Format *amount* as `<symbol><amount>` HALF_UP to 2 decimals."""\n'
        '    sym = CURRENCY_SYMBOLS.get(currency, currency)\n'
        '    q = Decimal(str(amount)).quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)\n'
        '    return f"{sym}{q}"\n'
    )
    for name in ("cart.py", "invoice.py", "discount.py"):
        p = dest / "shoplib" / name
        src = p.read_text()
        # drop the local buggy helper entirely
        src = re.sub(
            r"def _format_money\(.*?\n(?=(?:class |CURRENCY_SYMBOLS|def [a-z_]+\(|\Z))",
            "",
            src,
            flags=re.S,
        )
        src = src.replace('CURRENCY_SYMBOLS = {"USD": "$", "EUR": "\u20ac"}\n', "")
        src = src.replace("from typing import List\n", "from typing import List\n")
        if "from .money import format_money" not in src:
            # insert import after the module docstring/first import block
            lines = src.splitlines()
            insert_at = 0
            for i, ln in enumerate(lines):
                if ln.startswith(("import ", "from ")) or ln.startswith('"""') or ln == "":
                    insert_at = i + 1
                elif ln and not ln.startswith((" ", "\t", "#")):
                    break
            lines.insert(insert_at, "from .money import format_money")
            src = "\n".join(lines) + "\n"
        src = src.replace("_format_money(", "format_money(")
        p.write_text(src)


def main() -> int:
    work = Path(__file__).resolve().parent.parent / "build" / "bench-ref"
    shutil.rmtree(work, ignore_errors=True)
    failures = 0
    for tid, solver, fixture in (
        ("01", solve_01, "01_paren_groups"),
        ("03", solve_03, "03_bugfix"),
        ("04", solve_04, "04_feature"),
        ("05", solve_05, "05_multifile"),
    ):
        dest = _fresh(fixture, work / fixture)
        solver(dest)
        ok, details = H.verify(tid, dest)
        print(f"{tid}: {'PASS' if ok else 'FAIL'} :: {details[:300]}")
        if not ok:
            failures += 1
    print("ref-solution check:", "PASS" if failures == 0 else f"FAIL ({failures})")
    return 0 if failures == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
# EOF: "ref_solution.py"