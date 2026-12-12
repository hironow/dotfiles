"""Run the installed Lighthouse CLI; never install packages or stop another listener."""

import json
import math
import subprocess
import sys
from contextlib import contextmanager
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import quote

CATEGORIES = ("performance", "accessibility", "best-practices", "seo")


@contextmanager
def served(target: str):
    if target.startswith(("http://", "https://")):
        yield target
        return
    page = Path(target).resolve(strict=True)
    if not page.is_file():
        raise ValueError("expected an HTML file")
    handler = partial(SimpleHTTPRequestHandler, directory=str(page.parent))
    with ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        worker = Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            yield f"http://127.0.0.1:{server.server_port}/{quote(page.name)}"
        finally:
            server.shutdown()
            worker.join()


def score(target: str) -> int:
    cli = Path("node_modules/lighthouse/cli/index.js").resolve(strict=True)
    with served(target) as url:
        result = subprocess.run(
            [
                "bun",
                str(cli),
                url,
                "--output=json",
                "--quiet",
                "--chrome-flags=--headless --disable-gpu",
                "--only-categories=" + ",".join(CATEGORIES),
            ],
            check=True,
            stdout=subprocess.PIPE,
            timeout=180,
        )
    data = json.loads(result.stdout)
    if (
        not isinstance(data, dict)
        or data.get("runtimeError")
        or not isinstance(data.get("categories"), dict)
    ):
        raise ValueError("missing Lighthouse results or runtime error")
    values = []
    for name in CATEGORIES:
        group = data["categories"].get(name)
        value = group.get("score") if isinstance(group, dict) else None
        if (
            not isinstance(value, (int, float))
            or isinstance(value, bool)
            or not 0 <= value <= 1
        ):
            raise ValueError(f"invalid Lighthouse score for {name}")
        values.append(value)
    return math.floor(sum(values) * 100 / len(values) + 0.5)


if __name__ == "__main__":
    try:
        print(f"lighthouse_avg: {score(sys.argv[1])}")
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        sys.exit(f"Lighthouse failed: {error}")
