# 12 — Postgres from Go

## Decisions

- **Driver:** pgx v5 (`pgxpool`), a native Postgres driver. It also builds the context into its `Query` and `Exec` functions.
- **Money type:** We use `int` because `float` has rounding errors for money, and `numeric` can't be scanned into an `int`, so `int` is a convenient choice.
- **Pool size:** We set max connections explicitly: first, to stay below the database's connection cap (we may have set the cap lower, and the default may be higher); second, to cap connection handling for performance and resource management.
