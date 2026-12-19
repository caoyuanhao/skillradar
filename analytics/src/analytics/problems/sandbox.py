"""Runs untrusted problem code (gen.py, brute.py written by a model) in a
throw-away container instead of on the host.

The container uses the judge's sandbox image (it has python3) with the same
posture as a judged submission: no network, read-only root, a small tmpfs,
uid 65534, no capabilities, no-new-privileges, bounded pids, memory and CPU.
Code goes in on stdin and results come back on stdout, so nothing on the
host is mounted.

The driver below runs inside the container. Given gen.py (tests(rng),
solve(inp) and optionally small(rng)) and optionally brute.py (brute(inp)),
it produces:

  tests   the hidden tests: tests(rng) inputs with solve() outputs
  small   small(rng) inputs with both solve() and brute() outputs
  samples solve() on each sample input

Each call gets its own time budget, so one slow brute force does not hide
the rest; errors are reported per call.
"""

from __future__ import annotations

import json
import os
import subprocess

IMAGE = os.environ.get("JUDGE_SANDBOX_IMAGE", "skillradar/judge-sandbox:1")

DRIVER = r"""
import importlib.util, json, random, signal, sys, traceback

req = json.load(sys.stdin)
real_stdout, sys.stdout = sys.stdout, sys.stderr  # problem code must not corrupt the result
for name, text in req["files"].items():
    with open("/tmp/" + name, "w", encoding="utf-8") as f:
        f.write(text)
sys.path.insert(0, "/tmp")
sys.setrecursionlimit(1_000_000)

class Timeout(Exception):
    pass

def why(e):
    return "".join(traceback.format_exception_only(type(e), e)).strip()[-300:]

def on_alarm(signum, frame):
    raise Timeout()

signal.signal(signal.SIGALRM, on_alarm)

def call(fn, arg, seconds):
    signal.setitimer(signal.ITIMER_REAL, seconds)
    try:
        out = fn(arg)
        if not isinstance(out, str):
            return None, f"returned {type(out).__name__}, not str"
        return out, None
    except Timeout:
        return None, f"took over {seconds} s"
    except BaseException as e:
        return None, why(e)
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)

def load(name):
    spec = importlib.util.spec_from_file_location(name, "/tmp/" + name + ".py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod

res = {"errors": [], "tests": [], "small": [], "samples": []}
try:
    gen = load("gen")
except BaseException as e:
    res["errors"].append("gen.py does not load: " + why(e))
    real_stdout.write(json.dumps(res)); sys.exit(0)
brute = None
if "brute.py" in req["files"]:
    try:
        brute = load("brute")
    except BaseException as e:
        res["errors"].append("brute.py does not load: " + why(e))

for s in req.get("samples", []):
    out, err = call(gen.solve, s, req["solve_seconds"])
    res["samples"].append({"output": out, "error": err})

def inputs(fn_name, seed):
    fn = getattr(gen, fn_name, None)
    if not callable(fn):
        res["errors"].append(f"gen.py must define {fn_name}(rng)")
        return []
    signal.setitimer(signal.ITIMER_REAL, req["generate_seconds"])
    try:
        got = list(fn(random.Random(seed)))
    except Timeout:
        res["errors"].append(f"{fn_name}() took over {req['generate_seconds']} s")
        return []
    except BaseException as e:
        res["errors"].append(f"{fn_name}() failed: " + why(e))
        return []
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
    bad = [i for i, x in enumerate(got) if not isinstance(x, str)]
    if bad:
        res["errors"].append(f"{fn_name}() item {bad[0]} is not a str")
        return []
    return got

if req.get("tests", True):
    for inp in inputs("tests", req["seed"]):
        out, err = call(gen.solve, inp, req["solve_seconds"])
        res["tests"].append({"input": inp, "expected": out, "error": err})

if req.get("small_count"):
    for inp in inputs("small", req["seed"] + ":small")[: req["small_count"]]:
        s_out, s_err = call(gen.solve, inp, req["solve_seconds"])
        if brute is None:
            b_out, b_err = None, "no brute.py"
        else:
            b_out, b_err = call(brute.brute, inp, req["brute_seconds"])
        res["small"].append({"input": inp, "solve": s_out, "solve_error": s_err,
                             "brute": b_out, "brute_error": b_err})

real_stdout.write(json.dumps(res))
"""


class SandboxError(Exception):
    pass


def run(
    files: dict[str, str],
    *,
    seed: str,
    samples: list[str] = (),
    tests: bool = True,
    small_count: int = 0,
    solve_seconds: float = 20,
    brute_seconds: float = 5,
    generate_seconds: float = 60,
    timeout: float = 600,
    memory_mb: int = 2048,
) -> dict:
    """Runs the driver on gen.py (and brute.py) in a sandbox container."""
    cmd = [
        "docker", "run", "--rm", "-i",
        "--network", "none",
        "--read-only",
        "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
        "--user", "65534:65534",
        "--cap-drop", "ALL",
        "--security-opt", "no-new-privileges",
        "--pids-limit", "64",
        "--memory", f"{memory_mb}m", "--memory-swap", f"{memory_mb}m",
        "--cpus", "1",
        "--entrypoint", "python3",
        "--label", "skillradar.problems=generate",
        IMAGE, "-I", "-c", DRIVER,
    ]  # fmt: skip
    req = {
        "files": files,
        "seed": seed,
        "samples": list(samples),
        "tests": tests,
        "small_count": small_count,
        "solve_seconds": solve_seconds,
        "brute_seconds": brute_seconds,
        "generate_seconds": generate_seconds,
    }
    try:
        proc = subprocess.run(
            cmd, input=json.dumps(req), capture_output=True, text=True, encoding="utf-8",
            timeout=timeout, check=False,
        )  # fmt: skip
    except subprocess.TimeoutExpired as e:
        raise SandboxError(f"generation took over {timeout:.0f} s") from e
    except FileNotFoundError as e:
        raise SandboxError("docker is not installed or not on PATH") from e
    if proc.returncode != 0:
        detail = (proc.stderr or proc.stdout).strip()[-500:]
        if proc.returncode == 137:
            detail = f"killed (out of memory at {memory_mb} MB?) {detail}"
        raise SandboxError(f"sandbox exited {proc.returncode}: {detail}")
    try:
        return json.loads(proc.stdout)
    except json.JSONDecodeError as e:
        head = proc.stdout[:200]
        raise SandboxError(f"sandbox printed something other than JSON: {head!r}") from e
