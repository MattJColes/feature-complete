"""The notes command line.

python -m notes serve     serve on :8000 (PORT changes it)
python -m notes migrate   apply the database migrations
python -m notes seed      create the demo users and their first notes
"""

import os
import sys

from notes import db


def main(argv: list[str]) -> int:
    cmd = argv[0] if argv else "serve"
    if cmd == "serve":
        import uvicorn

        from notes.app import create_app

        uvicorn.run(create_app(), host="0.0.0.0", port=int(os.environ.get("PORT", "8000")))
        return 0
    if cmd == "migrate":
        applied = db.migrate(db.engine_from_env())
        print(f"migrate: applied {len(applied)}: {', '.join(applied) or 'none'}")
        return 0
    if cmd == "seed":
        from notes.seed import seed

        for line in seed(db.engine_from_env()):
            print(f"seed: {line}")
        return 0
    print(f"unknown command {cmd!r}; use serve, migrate or seed", file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
