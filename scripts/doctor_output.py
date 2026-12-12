"""Write doctor findings to the line-oriented shell protocol."""

from collections.abc import Iterable

from doctor_lines import Line, fmt


def emit(lines: Iterable[Line]) -> None:
    for line in lines:
        print(fmt(line))
