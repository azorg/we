# File: "make_fixtures.py"
"""Generate benchmark task fixtures (starter files + hidden tests).

Deterministic generator: running it twice yields identical files, so the
benchmark is reproducible from the repository alone. Output goes to
build/bench-fixtures/<task-id>/ (generated area, not committed sources).
"""

import json
import shutil
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "build" / "bench-fixtures"


def write(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    print(f"wrote {path.relative_to(ROOT)}")


def task01() -> None:
    """HumanEval/1 starter: prompt with `pass` (official dataset)."""
    data = json.loads((ROOT / "bench" / "humaneval_1.json").read_text())
    dest = OUT / "01_paren_groups"
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(parents=True)
    write(dest / "solution.py", data["prompt"] + "    pass\n")
    write(
        dest / "test_examples.py",
        "from solution import separate_paren_groups\n"
        "assert separate_paren_groups('( ) (( )) (( )( ))') == ['()', '(())', '(()())']\n"
        "print('examples: ok')\n",
    )


STATSLIB_INIT = '''"""Statistical helpers (with deliberate bugs for the benchmark)."""

from .core import mean, median, variance, running_average, rolling_sum

__all__ = ["mean", "median", "variance", "running_average", "rolling_sum"]
'''

STATSLIB_CORE = '''"""Core statistical helpers.

Each function documents its intended behavior; the implementation has
deliberate bugs that must be fixed.
"""

from typing import Iterable, List


def mean(values: Iterable[float]) -> float:
    """Arithmetic mean of *values*.

    Examples:
        mean([1, 2, 3]) == 2.0
        mean([2.5, 3.5]) == 3.0
    """
    vals = list(values)
    if not vals:
        return 0.0
    return sum(vals) / len(vals)


def median(values: Iterable[float]) -> float:
    """Median of *values* (average of the two middle values for even n).

    Examples:
        median([3, 1, 2]) == 2.0
        median([1, 2, 3, 4]) == 2.5
    """
    vals = sorted(values)
    n = len(vals)
    if n == 0:
        raise ValueError("median of empty sequence")
    mid = n // 2
    if n % 2 == 1:
        return float(vals[mid])
    return float(vals[mid - 1] + vals[mid]) / 2.0


def variance(values: Iterable[float]) -> float:
    """Population variance of *values*.

    Examples:
        variance([1, 2, 3, 4]) == 1.25
        variance([5]) == 0.0
    """
    vals = list(values)
    if not vals:
        raise ValueError("variance of empty sequence")
    m = mean(vals)
    return sum((v - m) ** 2 for v in vals) / len(vals)


def running_average(values: Iterable[float]) -> List[float]:
    """Average of the first k values for k = 1..n (prefix averages).

    Examples:
        running_average([1, 2, 3]) == [1.0, 1.5, 2.0]
    """
    vals = list(values)
    out: List[float] = []
    total = 0.0
    for v in vals:
        total += v
        out.append(total / len(vals))
    return out


def rolling_sum(values: Iterable[float], window: int) -> List[float]:
    """Sums of every contiguous window of length *window*.

    Examples:
        rolling_sum([1, 2, 3, 4], 2) == [3.0, 5.0, 7.0]
        rolling_sum([1, 2, 3], 5) == []
    """
    vals = list(values)
    if window <= 0:
        raise ValueError("window must be positive")
    out: List[float] = []
    for i in range(len(vals) - window + 1):
        out.append(float(sum(vals[i : i + window])))
    return out
'''

STATSLIB_SELFTEST = '''"""Self-test entry: `python3 -m statslib.selftest`."""

import sys


def main() -> int:
    from .core import mean, median, variance, running_average, rolling_sum

    checks = [
        (mean([1, 2, 3]), 2.0),
        (mean([2.5, 3.5]), 3.0),
        (median([3, 1, 2]), 2.0),
        (median([1, 2, 3, 4]), 2.5),
        (variance([1, 2, 3, 4]), 1.25),
        (variance([5]), 0.0),
        (running_average([1, 2, 3]), [1.0, 1.5, 2.0]),
        (rolling_sum([1, 2, 3, 4], 2), [3.0, 5.0, 7.0]),
        (rolling_sum([1, 2, 3], 5), []),
    ]
    failed = 0
    for got, want in checks:
        ok = got == want or (
            isinstance(want, float) and isinstance(got, float) and abs(got - want) < 1e-9
        )
        if not ok:
            failed += 1
            print(f"FAIL: got {got!r}, want {want!r}")
    print("selftest: ok" if failed == 0 else f"selftest: {failed} failures")
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
'''


def task03() -> None:
    dest = OUT / "03_bugfix"
    if dest.exists():
        shutil.rmtree(dest)
    write(dest / "statslib" / "__init__.py", STATSLIB_INIT)
    write(dest / "statslib" / "core.py", STATSLIB_CORE)
    write(dest / "statslib" / "selftest.py", STATSLIB_SELFTEST)


REPORTLIB_INIT = '''"""Sales report library."""

from .data import Record, load_sample
from .table import format_table, totals_by_region, totals_by_product

__all__ = ["Record", "load_sample", "format_table", "totals_by_region", "totals_by_product"]
'''

REPORTLIB_DATA = '''"""Sales records data access."""

from dataclasses import dataclass
from typing import List

SAMPLE = [
    (1, "2026-01-05", "north", "widget", 10.0),
    (2, "2026-01-06", "south", "widget", 20.0),
    (3, "2026-01-06", "north", "gadget", 5.25),
    (4, "2026-01-07", "east", "gadget", 7.5),
    (5, "2026-01-08", "south", "gizmo", 100.0),
]


@dataclass(frozen=True)
class Record:
    id: int
    date: str
    region: str
    product: str
    amount: float


def load_sample() -> List[Record]:
    """Return the bundled sample sales records (order preserved)."""
    return [Record(*row) for row in SAMPLE]
'''

REPORTLIB_TABLE = '''"""Aggregation and text-table rendering."""

from collections import defaultdict
from typing import Dict, List

from .data import Record


def totals_by_region(records: List[Record]) -> Dict[str, float]:
    """Sum of amounts grouped by region."""
    out: Dict[str, float] = defaultdict(float)
    for r in records:
        out[r.region] += r.amount
    return dict(out)


def totals_by_product(records: List[Record]) -> Dict[str, float]:
    """Sum of amounts grouped by product."""
    out: Dict[str, float] = defaultdict(float)
    for r in records:
        out[r.product] += r.amount
    return dict(out)


def format_table(records: List[Record]) -> str:
    """Render records as a fixed-width text table (id, date, region, product, amount)."""
    lines = ["ID  DATE        REGION  PRODUCT  AMOUNT"]
    for r in records:
        lines.append(f"{r.id:<3} {r.date:<11} {r.region:<7} {r.product:<8} {r.amount:>7.2f}")
    return "\\n".join(lines)
'''

REPORTLIB_MAIN = '''"""CLI entry: `python3 -m reportlib` prints the sample report."""

from .data import load_sample
from .table import format_table


def main() -> None:
    print(format_table(load_sample()))


if __name__ == "__main__":
    main()
'''


def task04() -> None:
    dest = OUT / "04_feature"
    if dest.exists():
        shutil.rmtree(dest)
    write(dest / "reportlib" / "__init__.py", REPORTLIB_INIT)
    write(dest / "reportlib" / "data.py", REPORTLIB_DATA)
    write(dest / "reportlib" / "table.py", REPORTLIB_TABLE)
    write(dest / "reportlib" / "__main__.py", REPORTLIB_MAIN)


SHOP_INIT = '''"""Shop library (cart, invoices, discounts)."""

from .cart import Cart, Item
from .discount import apply_discount
from .invoice import make_invoice

__all__ = ["Cart", "Item", "apply_discount", "make_invoice"]
'''

SHOP_CART = '''"""Shopping cart with price formatting."""

from typing import List

CURRENCY_SYMBOLS = {"USD": "$", "EUR": "\\u20ac"}


def _format_money(amount: float, currency: str) -> str:
    # BUG: rounds with round() (banker's rounding) and ignores precision
    sym = CURRENCY_SYMBOLS.get(currency, currency)
    return f"{sym}{round(amount, 1)}"


class Item:
    def __init__(self, name: str, price: float):
        self.name = name
        self.price = price


class Cart:
    def __init__(self):
        self.items: List[Item] = []

    def add(self, name: str, price: float) -> None:
        self.items.append(Item(name, price))

    def total(self) -> float:
        return sum(i.price for i in self.items)

    def formatted_total(self, currency: str = "USD") -> str:
        return _format_money(self.total(), currency)
'''

SHOP_INVOICE = '''"""Invoice generation with price formatting."""

from typing import List
from .cart import Cart

CURRENCY_SYMBOLS = {"USD": "$", "EUR": "\\u20ac"}


def _format_money(amount: float, currency: str) -> str:
    # BUG: truncates instead of rounding
    sym = CURRENCY_SYMBOLS.get(currency, currency)
    return f"{sym}{int(amount * 100) / 100:.2f}"


def make_invoice(cart: Cart, currency: str = "USD") -> str:
    lines = ["INVOICE"]
    for i in cart.items:
        lines.append(f"{i.name}: {_format_money(i.price, currency)}")
    lines.append(f"TOTAL: {_format_money(cart.total(), currency)}")
    return "\\n".join(lines)
'''

SHOP_DISCOUNT = '''"""Discounts with price formatting."""

CURRENCY_SYMBOLS = {"USD": "$", "EUR": "\\u20ac"}


def _format_money(amount: float, currency: str) -> str:
    # BUG: rounds HALF_UP but to 1 decimal
    sym = CURRENCY_SYMBOLS.get(currency, currency)
    return f"{sym}{round(amount + 0.05, 1)}"


def apply_discount(total: float, percent: float) -> float:
    """Discounted total after *percent* off (e.g. 10 -> 0.90 factor)."""
    return total * (1.0 - percent / 100.0)


def discounted_label(total: float, percent: float, currency: str = "USD") -> str:
    return _format_money(apply_discount(total, percent), currency)
'''

SHOP_SELFTEST = '''"""Self-test entry: `python3 -m shoplib.selftest`."""

import sys


def main() -> int:
    from .cart import Cart
    from .discount import apply_discount, discounted_label
    from .invoice import make_invoice

    cart = Cart()
    cart.add("widget", 10.0)
    cart.add("gadget", 2.345)
    total = cart.total()
    disc = apply_discount(total, 10.0)
    checks = [
        (round(total, 4), 12.345),
        (cart.formatted_total("USD"), "$12.35"),
        (discounted_label(total, 10.0, "USD"), "$11.11"),
        ("TOTAL: $12.35" in make_invoice(cart, "USD"), True),
    ]
    failed = 0
    for got, want in checks:
        if got != want:
            failed += 1
            print(f"FAIL: got {got!r}, want {want!r}")
    print("selftest: ok" if failed == 0 else f"selftest: {failed} failures")
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
'''


def task05() -> None:
    dest = OUT / "05_multifile"
    if dest.exists():
        shutil.rmtree(dest)
    write(dest / "shoplib" / "__init__.py", SHOP_INIT)
    write(dest / "shoplib" / "cart.py", SHOP_CART)
    write(dest / "shoplib" / "invoice.py", SHOP_INVOICE)
    write(dest / "shoplib" / "discount.py", SHOP_DISCOUNT)
    write(dest / "shoplib" / "selftest.py", SHOP_SELFTEST)


def main() -> int:
    task01()
    task03()
    task04()
    task05()
    print("fixtures generated")
    return 0


if __name__ == "__main__":
    sys.exit(main())
# EOF: "make_fixtures.py"