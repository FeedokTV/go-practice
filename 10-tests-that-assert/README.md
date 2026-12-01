# 10 - Tests that actually assert

## Results

### What each test checks

| Test | What it checks |
|------|----------------|
| `TestRunV1` | A run with normal inputs, a living context and a non-error processor should not return an error. We also check that our processor recorded `maxInFlight` numbers not more than workers, so the main logic is alive. |
| `TestRunV1BreaksAfter2Jobs` | After the second job, the processor should return an error and cause an error for the worker. We assume that `err` was returned and the error is what we set in the breakable processor. We also check `maxInFlight` goroutines at the same time, and calls, so we check that not all jobs are finished. |
| `TestRunV1WithCanceledContext` | A run with a dead context. An error should be returned, and it should be a canceled context via `errors.Is`, and we assume zero calls of the processor (finished) because the context is dead. |

### Mutation table

One break at a time in `main.go`, restored before the next.

| # | Assertion | Break | What turned red |
|---|-----------|-------|-----------------|
| 1 | `TestRunV1ZeroJobsError`: `err == nil` (`runv1_test.go:18`) | removed the `len(in) == 0` check | `runv1_test.go:19: expected error for zero jobs len, got nil` |
| 2 | `TestRunV1ZeroMaxWorkersError`: `err == nil` (`runv1_test.go:36`) | removed the `maxWorkers <= 0` check | `runv1_test.go:37: expected error for zero max workers len, got nil` |
| 3 | `TestRunV1ZeroNilProcessorFuncError`: `err == nil` (`runv1_test.go:54`) | changed the error in the `process == nil` check to `return nil` (removing the check or emptying its body only panics in `worker`, before this check runs) | `runv1_test.go:55: expected error for nil func, got nil` |
| 5 | `TestRunV1WithCanceledContext`: `calls.Load() > 0` (`runv1_test.go:84`) | removed `return` under `if ctx.Err() != nil` in `worker` (`main.go:23`) | `runv1_test.go:85: expected zero calls for procoessor, got 1` (red in 153 of 300 runs) |
| 6 | `TestRunV1ZeroJobsError`: error text (`runv1_test.go:22`) | changed the error text in the `len(in) == 0` check (`RunV1`) to "broken text" | `runv1_test.go:23: expected error for zero jobs len, got: broken text` |
| 7 | `TestRunV1ZeroMaxWorkersError`: error text (`runv1_test.go:40`) | changed the error text in the `maxWorkers <= 0` check | `runv1_test.go:41: expected error for zero max workers, got: max workers must be234234 more than zero` |
| 8 | `TestRunV1ZeroNilProcessorFuncError`: error text (`runv1_test.go:58`) | changed the error text in the `process == nil` check | `runv1_test.go:59: expected error for nil process func, got: proce234ss func cannot be nil` |
| 9 | `TestRunV1WithCanceledContext`: `err == nil` (`runv1_test.go:76`) | removed `return ctx.Err()` | `runv1_test.go:77: expected error for canceled context, got nil` |
| 10 | `TestRunV1WithCanceledContext`: `errors.Is` (`runv1_test.go:80`) | returned another error instead of `ctx.Err()` | `runv1_test.go:81: expected error for canceled context, got: some err` |
| 11 | `TestRunV1`: `err != nil` (`runv1_test.go:100`) | changed the final `return nil` to return an error | `runv1_test.go:101: unexpected error occured for normal run: DAMN!` |
| 12 | `TestRunV1`: goroutine check (`runv1_test.go:104`) | removed the `wg.Wait()` before `close(done)`; the worker sleeps a minute after `process` | `runv1_test.go:105: still gorutines after run` (red in 6 of 100 runs) |
| 13 | `TestRunV1BreaksAfter2Jobs`: `err == nil` (`runv1_test.go:125`) | same break as 12 | `runv1_test.go:126: expected error got nil` (red in 100 of 100 runs) |
| 14 | `TestRunV1BreaksAfter2Jobs`: goroutine check (`runv1_test.go:133`) | commented out `defer cancel()` and, in the `errors` case, `cancel()`, `wg.Wait()` and `close(errors)` | `runv1_test.go:134: still gorutines after run` (red in 28 of 30 runs) |
| 15 | `TestRunV1`: `maxInFlight` (`runv1_test.go:108`) | one goroutine per job instead of `maxWorkers` | `runv1_test.go:109: in flight gorutines is 8, expected not more than: 2` (red in 50 of 50 runs) |
| 16 | `TestRunV1BreaksAfter2Jobs`: `maxInFlight` (`runv1_test.go:137`) | same break as 15 | `runv1_test.go:138: in flight gorutines is 3, expected not more than: 2` (red in 100 of 100 runs) |
| 17 | `TestRunV1BreaksAfter2Jobs`: `calls` (`runv1_test.go:141`) | same break as 15 | `runv1_test.go:142: calls not prematurely, jobs completed: 8` (red in 10 of 100 runs) |
| 18 | `TestRunV1BreaksAfter2Jobs`: error text (`runv1_test.go:129`) | in `worker`, sent `fmt.Errorf("sdfsdf")` to `errors` instead of `err` | `runv1_test.go:130: unexepcted error, want: "oopsie", got: sdfsdf` (red in 50 of 50 runs) |


### Removed checks

- `TestRunV1ZeroMaxWorkersError`, `calls`: trivially impossible to break, because we are ranging over the number of `maxWorkers`.
- `TestRunV1ZeroJobsError`, `calls`: if the return doesn't work, there are no possible calls; for that we have Fatal.

### Coverage

`go test -cover .` (2026-12-01): 96.4% (20 of 20 runs).

### D

Red, before `TransferMoney` existed (2026-12-01, `go test -run TestTransfer .`):

```text
# go-practice/10-tests-that-assert [go-practice/10-tests-that-assert.test]
.\runv1_test.go:197:11: undefined: TransferMoney
FAIL	go-practice/10-tests-that-assert [build failed]
FAIL
```

Green (2026-12-01, `go test -race -v -run TestTransfer .`):

```text
--- PASS: TestTransfer (0.00s)
    --- PASS: TestTransfer/empty_sender_ID (0.00s)
    --- PASS: TestTransfer/empty_receiver_ID (0.00s)
    --- PASS: TestTransfer/insufficient_balance (0.00s)
    --- PASS: TestTransfer/successful_transfer (0.00s)
PASS
ok  	go-practice/10-tests-that-assert	1.029s
```
