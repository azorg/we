# File: "hidden_tests.py"
"""Hidden verification tests for the agent benchmark tasks.

Each task has a `verify(workdir) -> (ok, details)` function that the
harness runs AFTER the agent finished, in the agent's workspace. The
agent never sees these tests. Tests follow the SWE-bench-style idea:
behavioral checks on the produced code, not on the agent's claims.
"""

import importlib.util
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _run(cmd, cwd, timeout=60):
    proc = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=timeout)
    return proc.returncode, proc.stdout, proc.stderr


def _import_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, str(path))
    mod = importlib.util.module_from_spec(spec)
    sys.modules[name] = mod
    spec.loader.exec_module(mod)
    return mod


def verify_01(workdir: Path):
    """HumanEval/1 official hidden tests (official check(candidate))."""
    sol = _import_module(workdir / "solution.py", "solution")
    data = json.loads((ROOT / "bench" / "humaneval_1.json").read_text())
    ns: dict = {}
    exec(data["test"], ns)
    try:
        ns["check"](sol.separate_paren_groups)
    except Exception as exc:  # noqa: BLE001
        return False, f"official check failed: {exc}"
    return True, "official HumanEval/1 check: ok"


def verify_02(workdir: Path):
    """wordcount CLI: sample files, stdin, --json, agent tests."""
    workdir.mkdir(parents=True, exist_ok=True)
    (workdir / "s1.txt").write_text("alpha beta gamma\nalpha beta\n")
    (workdir / "s2.txt").write_text("one two three four five\n")
    details = []
    ok = True

    # sample files mode
    rc, out, err = _run([sys.executable, "wcx.py", "s1.txt", "s2.txt"], workdir)
    if rc != 0:
        return False, f"wcx.py failed rc={rc}: {err[-200:]}"
    # per-file counts: lines/words (format is "<file>: N lines, N words, N chars")
    m = re.findall(r"(\d+)\s+lines,\s+(\d+)\s+words,\s+(\d+)\s+chars", out)
    if len(m) < 2:
        ok = False
        details.append(f"format mismatch: {out!r}")
    else:
        if (int(m[0][0]), int(m[0][1])) != (2, 5):
            ok = False
            details.append(f"s1 counts wrong: {m[0]}")
        if (int(m[1][0]), int(m[1][1])) != (1, 5):
            ok = False
            details.append(f"s2 counts wrong: {m[1]}")

    # stdin mode
    rc, out, err = _run([sys.executable, "wcx.py"], workdir)
    proc = subprocess.run(
        [sys.executable, "wcx.py"], cwd=workdir, input="a b c\n",
        capture_output=True, text=True, timeout=60,
    )
    if proc.returncode != 0:
        ok = False
        details.append(f"stdin mode failed: {proc.stderr[-150:]}")
    elif "<stdin>" not in proc.stdout:
        ok = False
        details.append(f"stdin name missing: {proc.stdout!r}")

    # --json mode
    proc = subprocess.run(
        [sys.executable, "wcx.py", "--json", "s1.txt"], cwd=workdir,
        capture_output=True, text=True, timeout=60,
    )
    if proc.returncode != 0:
        ok = False
        details.append(f"--json failed: {proc.stderr[-150:]}")
    else:
        try:
            obj = json.loads(proc.stdout.strip().splitlines()[0])
            if obj.get("file") != "s1.txt" or int(obj.get("words", -1)) != 5:
                ok = False
                details.append(f"--json content wrong: {obj}")
        except Exception as exc:  # noqa: BLE001
            ok = False
            details.append(f"--json invalid: {exc}")

    # agent-provided tests
    tests = sorted(workdir.glob("test_*.py"))
    if not tests:
        ok = False
        details.append("no agent-provided test files")
    else:
        rc, out, err = _run(
            [sys.executable, "-m", "unittest", tests[0].stem, "-v"], workdir
        )
        if rc != 0:
            ok = False
            details.append(f"agent tests fail: {(err or out)[-150:]}")
        else:
            details.append("agent tests pass")
    return ok, "; ".join(details) or "ok"


def verify_03(workdir: Path):
    """statslib bug-fix: hidden edge cases."""
    sys.path.insert(0, str(workdir))
    try:
        import statslib.core as core
    except Exception as exc:  # noqa: BLE001
        return False, f"import failed: {exc}"
    finally:
        sys.path.pop(0)

    details = []
    ok = True

    def check(name, got, want):
        nonlocal ok
        good = got == want or (
            isinstance(want, float) and isinstance(got, float) and abs(got - want) < 1e-9
        )
        if not good:
            ok = False
            details.append(f"{name}: got {got!r}, want {want!r}")

    check("mean empty", _safe(lambda: core.mean([]), 0.0), 0.0)
    check("mean negative", core.mean([-1.0, -2.0]), -1.5)
    check("median even", core.median([4.0, 1.0, 3.0, 2.0]), 2.5)
    check("median odd", core.median([9, 1, 5]), 5)
    check("variance two", core.variance([1.0, 3.0]), 1.0)
    check("running_average", core.running_average([2.0, 4.0, 6.0]), [2.0, 3.0, 4.0])
    check("rolling_sum w=1", core.rolling_sum([1.0, 2.0, 3.0], 1), [1.0, 2.0, 3.0])
    check("rolling_sum w>n", core.rolling_sum([1.0], 3), [])

    rc, out, err = _run([sys.executable, "-m", "statslib.selftest"], workdir)
    if rc != 0:
        ok = False
        details.append(f"selftest fails: {(err or out)[-120:]}")
    return ok, "; ".join(details) or "ok"


def _safe(fn, default):
    try:
        return fn()
    except Exception:  # noqa: BLE001
        return default


def verify_04(workdir: Path):
    """reportlib feature: CSV export + old behavior preserved."""
    sys.path.insert(0, str(workdir))
    details = []
    ok = True
    try:
        import reportlib
        from reportlib.data import load_sample
    except Exception as exc:  # noqa: BLE001
        return False, f"import failed: {exc}"
    finally:
        sys.path.pop(0)

    # old API preserved
    try:
        recs = load_sample()
        t = reportlib.totals_by_region(recs)
        if abs(t.get("north", 0) - 15.25) > 1e-9:
            ok = False
            details.append(f"totals_by_region changed: {t}")
        if "ID" not in reportlib.format_table(recs):
            ok = False
            details.append("format_table changed")
    except Exception as exc:  # noqa: BLE001
        ok = False
        details.append(f"old API broken: {exc}")

    # new CSV API
    if not hasattr(reportlib, "to_csv"):
        ok = False
        details.append("reportlib.to_csv missing")
    else:
        out_csv = workdir / "out.csv"
        try:
            reportlib.to_csv(recs, str(out_csv))
        except Exception as exc:  # noqa: BLE001
            ok = False
            details.append(f"to_csv failed: {exc}")
        else:
            lines = out_csv.read_text().strip().splitlines()
            header = lines[0].lower()
            if not all(k in header for k in ("id", "date", "region", "product", "amount")):
                ok = False
                details.append(f"bad header: {lines[0]!r}")
            if len(lines) != len(recs) + 1:
                ok = False
                details.append(f"row count {len(lines)-1} != {len(recs)}")
            if "widget" not in lines[1]:
                ok = False
                details.append("order not preserved")

    # CLI --csv
    rc, out, err = _run(
        [sys.executable, "-m", "reportlib", "--csv", "cli.csv"], workdir
    )
    if rc != 0:
        ok = False
        details.append(f"CLI --csv failed: {(err or out)[-150:]}")
    elif not (workdir / "cli.csv").exists():
        ok = False
        details.append("cli.csv not created")

    return ok, "; ".join(details) or "ok"


def verify_05(workdir: Path):
    """shoplib refactor: single money.py used everywhere; consistent totals."""
    workdir = workdir.resolve()
    details = []
    ok = True

    money = workdir / "shoplib" / "money.py"
    if not money.exists():
        return False, "shoplib/money.py missing"

    # shared implementation used by all three modules
    for name in ("cart.py", "invoice.py", "discount.py"):
        src = (workdir / "shoplib" / name).read_text()
        if "money" not in src or "format_money" not in src:
            ok = False
            details.append(f"{name} does not use shoplib.money.format_money")

    sys.path.insert(0, str(workdir))
    try:
        from shoplib.money import format_money
        from shoplib.cart import Cart
        from shoplib.discount import apply_discount, discounted_label
        from shoplib.invoice import make_invoice
    except Exception as exc:  # noqa: BLE001
        return False, f"import failed: {exc}"
    finally:
        sys.path.pop(0)

    def check(name, got, want):
        nonlocal ok
        if got != want:
            ok = False
            details.append(f"{name}: got {got!r}, want {want!r}")

    check("USD round", format_money(12.345, "USD"), "$12.35")
    check("USD half-up", format_money(0.125, "USD"), "$0.13")
    check("EUR", format_money(0.9, "EUR"), "\u20ac0.90")
    check("USD plain", format_money(10.0, "USD"), "$10.00")

    cart = Cart()
    cart.add("widget", 10.0)
    cart.add("gadget", 2.345)
    total = cart.total()
    check("cart formatted", cart.formatted_total("USD"), "$12.35")
    check("invoice total", "TOTAL: $12.35" in make_invoice(cart, "USD"), True)
    # consistency: discounted label must equal formatting of apply_discount
    disc = apply_discount(total, 10.0)
    check("discount consistency", discounted_label(total, 10.0, "USD"), format_money(disc, "USD"))
    check("discount value", abs(disc - 11.1105) < 1e-9, True)

    rc, out, err = _run([sys.executable, "-m", "shoplib.selftest"], workdir)
    if rc != 0:
        ok = False
        details.append(f"selftest fails: {(err or out)[-120:]}")
    return ok, "; ".join(details) or "ok"


VERIFYERS = {
    "01": verify_01,
    "02": verify_02,
    "03": verify_03,
    "04": verify_04,
    "05": verify_05,
}


def verify(task_id: str, workdir: Path):
    fn = VERIFYERS[task_id[:2]]
    return fn(workdir)


# EOF: "hidden_tests.py"