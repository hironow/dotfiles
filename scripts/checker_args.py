"""The arguments of a script that repairs unless it is told --check.

Such a script changes the agents' own files on a plain run. Parsing here stops
--help and an argument it does not know before any of that starts; a prefix such
as --chec is refused too, never guessed.
"""

import argparse


def parser(doc: str | None) -> argparse.ArgumentParser:
    """A parser with --check; the script adds its own options."""
    made = argparse.ArgumentParser(
        description=doc,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
    )
    made.add_argument("--check", action="store_true", help="report only")
    return made
