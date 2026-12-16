"""Seeds the demo users and their first notes.

Each user's password comes from an environment variable, so no password is
written in the code. A user who already has notes gets no more.
"""

import os

from sqlalchemy import Engine

from notes import store

USERS = [
    {
        "email": "alice@fc.test",
        "name": "Alice",
        "password_env": "FC_ALICE_PW",
        "notes": [
            ("Groceries", "Milk, eggs, sourdough bread and coffee beans."),
            ("Weekend trip", "Book the train to Melbourne and pack the rain jacket."),
            ("Team meeting", "Agenda: budget review, hiring plan and the Q3 roadmap."),
            ("Reading list", "Piranesi, The Overstory and Dune."),
        ],
    },
    {
        "email": "bob@fc.test",
        "name": "Bob",
        "password_env": "FC_BOB_PW",
        "notes": [
            ("Garden", "Plant tomatoes and basil once the frost has passed."),
        ],
    },
]


def seed(engine: Engine) -> list[str]:
    """Create or update the demo users and return a line per user."""
    lines = []
    with engine.begin() as conn:
        for u in USERS:
            password = os.environ.get(u["password_env"])
            if not password:
                raise RuntimeError(f"{u['password_env']} is not set")
            user_id = store.upsert_user(conn, u["email"], u["name"], password)
            added = 0
            if store.count_notes(conn, user_id) == 0:
                for title, body in u["notes"]:
                    store.create_note(conn, user_id, title, body)
                    added += 1
            lines.append(f"{u['email']}: notes added: {added}")
    return lines
