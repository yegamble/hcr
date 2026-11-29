#!/usr/bin/env python3
"""Small deterministic reader for the war-room findings ledger."""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

DEFAULT_LEDGER = Path(__file__).resolve().parents[1] / ".agents" / "war-room" / "ledger.json"
STATUSES = {"open", "resolved", "deferred", "rejected"}


class LedgerError(Exception):
    pass


def load(path: Path) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        raise LedgerError(f"cannot read valid ledger at {path}: {exc}") from exc
    if not isinstance(value, dict) or not isinstance(value.get("findings"), list) or not isinstance(value.get("events", []), list):
        raise LedgerError("ledger must be an object with findings and optional events arrays")
    ids: set[str] = set()
    for finding in value["findings"]:
        if not isinstance(finding, dict) or not isinstance(finding.get("id"), str) or not finding["id"].strip():
            raise LedgerError("each finding must be an object with a non-empty string id")
        if finding["id"] in ids:
            raise LedgerError(f"duplicate finding id: {finding['id']}")
        ids.add(finding["id"])
        if finding.get("status", "open") not in STATUSES:
            raise LedgerError(f"unknown status for {finding['id']}: {finding.get('status')}")
    return value


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ledger", type=Path, default=DEFAULT_LEDGER, help="ledger JSON path")
    sub = parser.add_subparsers(dest="command", required=True)
    live = sub.add_parser("live", help="list actionable findings")
    live.add_argument("--status", action="append", choices=sorted(STATUSES), help="filter status (repeatable; default: open)")
    live.add_argument("--priority", action="append", help="filter priority such as P0 (repeatable)")
    item = sub.add_parser("item", help="show one finding by id")
    item.add_argument("id")
    log = sub.add_parser("log", help="show the latest ledger events")
    log.add_argument("count", type=int, nargs="?", default=10)
    args = parser.parse_args(argv)
    try:
        ledger = load(args.ledger)
        if args.command == "live":
            statuses = set(args.status or ["open"])
            priorities = set(args.priority or [])
            findings = [x for x in ledger["findings"] if x.get("status", "open") in statuses and (not priorities or x.get("priority") in priorities)]
            print(json.dumps(findings, ensure_ascii=False, indent=2))
        elif args.command == "item":
            match = next((x for x in ledger["findings"] if x["id"] == args.id), None)
            if match is None:
                raise LedgerError(f"unknown finding id: {args.id}")
            print(json.dumps(match, ensure_ascii=False, indent=2))
        else:
            if args.count < 0:
                raise LedgerError("log count must be zero or greater")
            events = ledger.get("events", [])
            if any(not isinstance(x, dict) for x in events):
                raise LedgerError("each event must be an object")
            print(json.dumps(events[-args.count:] if args.count else [], ensure_ascii=False, indent=2))
        return 0
    except LedgerError as exc:
        print(f"ledger: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
