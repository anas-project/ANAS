#!/usr/bin/env python3
"""Run the fixed native BT completion counterexample in a disposable source tree.

ANAS_GOPEED_COMPLETION_SOURCE must point to an already prepared offline Gopeed
build tree outside GOMODCACHE. This script downloads nothing, changes no product
source, and removes only its exclusively created test file.
"""
# TEST_CASES: GPD-T-022
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def main() -> int:
    original = sys.argv[1:] == ["--original-counterexample"]
    if sys.argv[1:] and not original:
        raise SystemExit("only --original-counterexample is supported")
    supplied = os.environ.get("ANAS_GOPEED_COMPLETION_SOURCE", "")
    if not supplied or not Path(supplied).is_absolute():
        raise SystemExit("explicit disposable source tree required")
    root = Path(supplied).resolve(strict=True)
    if not any(part.startswith("anas-gopeed-") for part in root.parts):
        raise SystemExit("not a disposable Gopeed build tree")
    env = os.environ.copy()
    env.update(GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local")
    cache = Path(subprocess.check_output(
        ["go", "env", "GOMODCACHE"], cwd=root, env=env, text=True, timeout=15
    ).strip()).resolve()
    if root == cache or cache in root.parents:
        raise SystemExit("shared module cache refused")
    module = subprocess.check_output(
        ["go", "list", "-m", "-f", "{{.Path}}"], cwd=root, env=env,
        text=True, timeout=15,
    ).strip()
    if module != "github.com/GopeedLab/gopeed":
        raise SystemExit("unexpected source module")
    package = root / "internal/protocol/bt"
    expected = (
        "9a3f7f1af00308635a4345b98850b31920519a2600731999513d56809827dd7f"
        if original else
        "1dbde979f6147cad65c19d61215b2c4ed7ba18ec14be1612060b8c9c016d8f28"
    )
    if hashlib.sha256((package / "fetcher.go").read_bytes()).hexdigest() != expected:
        raise SystemExit("fixed production completion source differs")
    repository = Path(__file__).resolve().parents[3]
    template = repository / "modules/gopeed/engine/patches/verified-completion_test.go.in"
    fd, name = tempfile.mkstemp(prefix="anas_completion_", suffix="_test.go", dir=package)
    path = Path(name)
    try:
        with os.fdopen(fd, "wb") as test:
            test.write(template.read_bytes())
        command = ["go", "test", "-race", "-tags=nosqlite,disable_libutp", "-count=1",
                   "-run", "^TestANASBTCompletionRequiresPromotedNativeFile$", "-v"]
        command += [str((package / file).relative_to(root)) for file in
                    ["config.go", "dns_cache_resolver.go", "fetcher.go", path.name]]
        result = subprocess.run(command, cwd=root, env=env, text=True,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=60)
        print(result.stdout, end="")
        if original:
            observed = (result.returncode != 0
                        and "uncommitted part file was published" in result.stdout
                        and "panic:" not in result.stdout
                        and "DATA RACE" not in result.stdout)
            print("ORIGINAL_COMPLETION_DEFECT_OBSERVED", observed)
            return 0 if observed else 1
        return result.returncode
    finally:
        path.unlink(missing_ok=True)


if __name__ == "__main__":
    raise SystemExit(main())
