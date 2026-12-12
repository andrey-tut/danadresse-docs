#!/usr/bin/env python3
"""Command-line demo for danadresse_client.py.

    export DANADRESSE_API_KEY=dawa_test_...
    python demo.py                                   # runs every demo below
    python demo.py autocomplete "Rådhuspladsen 1"
    python demo.py adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
    python demo.py datavask "Strandvejen 100, 2900 Hellerup"
    python demo.py reverse 12.5683 55.6761
    python demo.py list --postnr 2900 --pages 2
"""
from __future__ import annotations

import argparse
import sys

from danadresse_client import DanadresseClient, DanadresseError


def cmd_autocomplete(c: DanadresseClient, args: argparse.Namespace) -> None:
    for s in c.autocomplete(args.q, per_side=5):
        print(f"{s['type']:<15} {s['forslagstekst']:<50} id={s['data'].get('id')}")


def cmd_adresse(c: DanadresseClient, args: argparse.Namespace) -> None:
    a = c.get_adresse(args.id)
    print(a["adressebetegnelse"])
    print("  adgangsadresse:", a["adgangsadresse"]["id"])


def cmd_datavask(c: DanadresseClient, args: argparse.Namespace) -> None:
    res = c.datavask(args.betegnelse)
    print("kategori:", res["kategori"])
    for r in res["resultater"][:3]:
        a = r["aktueladresse"] or r["adresse"]
        print(f"  {a['vejnavn']} {a['husnr']}, {a['postnr']} {a['postnrnavn']}  id={a['id']}"
              f"  afstand={r['vaskeresultat']['afstand']}")
    if res["kategori"] == "B":
        print("  One safe match with small spelling differences: save it with the official text.")
    if res["kategori"] == "C":
        print("  Uncertain match: let the user pick a candidate before saving.")


def cmd_reverse(c: DanadresseClient, args: argparse.Namespace) -> None:
    a = c.reverse(args.x, args.y)
    print(a["adressebetegnelse"], " id=", a["id"], sep="")


def cmd_list(c: DanadresseClient, args: argparse.Namespace) -> None:
    n = 0
    for a in c.iter_adresser(postnr=args.postnr, per_side=args.per_side,
                             max_pages=args.pages, struktur="mini"):
        n += 1
        if n <= 5:
            print(" ", a.get("betegnelse") or a.get("id"))
    print(f"{n} addresses read")
    print("rate limit headers:", c.last_rate_limit)


def cmd_all(c: DanadresseClient, _args: argparse.Namespace) -> None:
    demos = [
        ("autocomplete", cmd_autocomplete, argparse.Namespace(q="Rådhuspladsen 1")),
        ("adresse", cmd_adresse,
         argparse.Namespace(id="0a3f50ae-b4ee-32b8-e044-0003ba298018")),
        ("datavask", cmd_datavask,
         argparse.Namespace(betegnelse="Strandvejen 100, 2900 Hellerup")),
        ("reverse", cmd_reverse, argparse.Namespace(x=12.5683, y=55.6761)),
    ]
    for title, fn, ns in demos:
        print(f"== {title}")
        fn(c, ns)


def main() -> int:
    p = argparse.ArgumentParser(description="Danadresse API demo")
    sub = p.add_subparsers(dest="cmd")
    s = sub.add_parser("autocomplete"); s.add_argument("q"); s.set_defaults(fn=cmd_autocomplete)
    s = sub.add_parser("adresse"); s.add_argument("id"); s.set_defaults(fn=cmd_adresse)
    s = sub.add_parser("datavask"); s.add_argument("betegnelse"); s.set_defaults(fn=cmd_datavask)
    s = sub.add_parser("reverse"); s.add_argument("x", type=float); s.add_argument("y", type=float)
    s.set_defaults(fn=cmd_reverse)
    s = sub.add_parser("list")
    s.add_argument("--postnr", default="2900")
    s.add_argument("--per-side", type=int, default=100)
    s.add_argument("--pages", type=int, default=2, help="stop after this many pages")
    s.set_defaults(fn=cmd_list)
    args = p.parse_args()

    client = DanadresseClient.from_env()          # exits with a message if the key is unset
    try:
        getattr(args, "fn", cmd_all)(client, args)
    except DanadresseError as e:
        print(f"API error {e.status} ({e.code}): {e.message}", file=sys.stderr)
        if e.code == "quota_exceeded" and isinstance(e.details, dict):
            print(f"Refused until {e.details.get('resets_at')} ({e.details.get('reason')}). "
                  f"Upgrade or change the budget cap: {e.details.get('upgrade_url')}",
                  file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
