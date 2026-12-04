# 12 — Postgres from Go

## Decisions

- **Driver:** pgx v5 (`pgxpool`), a native Postgres driver. It also builds the context into its `Query` and `Exec` functions.
- **Money type:** We use `int` because `float` has rounding errors for money, and `numeric` can't be scanned into an `int`, so `int` is a convenient choice.
- **Pool size:** The default is `max(4, runtime.NumCPU())`. We need 10 because it is the right number for this number of tests, and we don't want running the tests to hold all available CPUs (other tests may be running).
