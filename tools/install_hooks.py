#!/usr/bin/env python3
"""Point this repository at the committed .githooks directory.

Run once after cloning:  python tools/install_hooks.py
The setting is local to this clone (core.hooksPath), so it never leaks into
other repositories or into global git configuration.
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main() -> int:
    hooks = ROOT / ".githooks"
    hook = hooks / "commit-msg"
    if not hook.is_file():
        print(f"缺少 {hook}")
        return 1
    subprocess.run(["git", "-C", str(ROOT), "config", "core.hooksPath", ".githooks"], check=True)
    subprocess.run(["git", "-C", str(ROOT), "update-index", "--chmod=+x", ".githooks/commit-msg"],
                   check=False)
    print("已启用 .githooks/commit-msg（提交信息遵循 Conventional Commits）")
    print("临时跳过：git commit --no-verify")
    return 0


if __name__ == "__main__":
    sys.exit(main())
