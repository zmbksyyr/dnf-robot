#!/usr/bin/env python3
"""Validate a commit message against Conventional Commits.

Used by the ``commit-msg`` hook; also runnable by hand:

    python tools/check_commit_msg.py --message "feat(pvf): add parser"
    python tools/check_commit_msg.py .git/COMMIT_EDITMSG
    python tools/check_commit_msg.py --selftest

Merge commits, revert commits and fixup!/squash! are always accepted.
The hook is a guard rail, not a gate: ``git commit --no-verify`` bypasses it.

Standard library only.
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

TYPES = ("feat", "fix", "refactor", "perf", "test", "docs", "build", "ci", "chore")
SUBJECT = re.compile(
    r"^(?P<type>" + "|".join(TYPES) + r")"
    r"(?P<scope>\([a-z0-9][a-z0-9./_-]*\))?"
    r"(?P<breaking>!)?: (?P<subject>.+)$"
)
ALLOWED_PREFIXES = ("Merge ", "Revert ", "fixup! ", "squash! ")
MAX_SUBJECT = 100


def problems(message: str) -> list[str]:
    lines = message.splitlines()
    while lines and not lines[0].strip():
        lines.pop(0)
    if not lines:
        return ["提交信息为空"]
    first = lines[0].rstrip()
    if first.startswith(ALLOWED_PREFIXES):
        return []
    if first.startswith("#"):
        return ["第一行是注释，无法判断提交类型"]
    match = SUBJECT.match(first)
    if not match:
        return [
            "第一行不是 Conventional Commits 格式：type(scope): subject",
            f"  type 只能是：{', '.join(TYPES)}",
            f"  实际：{first!r}",
        ]
    found = []
    subject = match.group("subject").strip()
    if not subject:
        found.append("subject 不能为空")
    if len(first) > MAX_SUBJECT:
        found.append(f"第一行 {len(first)} 字符，超过 {MAX_SUBJECT}")
    if found:
        return found
    return []


def selftest() -> int:
    cases = [
        ("feat(pvf): add parser", 0),
        ("fix: handle empty table", 0),
        ("refactor(dnf/party)!: drop legacy field", 0),
        ("chore(governance): add hook", 0),
        ("Merge branch 'x'", 0),
        ("fixup! feat(pvf): add parser", 0),
        ("", 1),
        ("add parser", 1),
        ("feat add parser", 1),
        ("feat(pvf) add parser", 1),
        ("feat(pvf): ", 1),
        ("wip: something", 1),
        ("feat(" + "a" * 120 + "): too long", 1),
    ]
    bad = 0
    for message, expected in cases:
        allowed = 0 if not problems(message) else 1
        if allowed != expected:
            bad += 1
            print(f"FAIL {message!r}: expected {'ok' if expected == 0 else 'reject'}")
    print(f"commit-msg selftest: {len(cases)} cases, {bad} failures")
    return 1 if bad else 0


def main() -> int:
    args = sys.argv[1:]
    if args == ["--selftest"]:
        return selftest()
    if len(args) == 2 and args[0] == "--message":
        message = args[1]
    elif len(args) == 1:
        message = Path(args[0]).read_text(encoding="utf-8", errors="replace")
    else:
        print("usage: check_commit_msg.py <COMMIT_EDITMSG> | --message TEXT | --selftest")
        return 2

    found = problems(message)
    if not found:
        return 0
    print("提交信息不符合 Conventional Commits：")
    for line in found:
        print("  " + line)
    print('示例：fix(pvf): 修正 stringtable 越界读取')
    print("确认无需修改时可用 git commit --no-verify 跳过。")
    return 1


if __name__ == "__main__":
    sys.exit(main())
