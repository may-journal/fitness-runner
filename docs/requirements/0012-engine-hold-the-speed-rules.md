# 0012 Hold the Speed Rules

## Why

Every run judges afresh and fast, and no pull request makes fitness slower, so nobody hand-types a timing table.

## Measurement

runs and pull requests that hold the speed rules

-

runs and pull requests

## Requirements

1. Holds a check to its budget
   1. GIVEN Developer has a check slower than its use cases allow
      1. WHEN fitness runs locally
         1. THEN it warns unless `budgetMode` is `fail` or `off`
         2. THEN any other `budgetMode` fails naming the three
         3. THEN `firstUseCaseMs` sets the budget of one use case
         4. THEN `useCaseScalePct` sets what each extra one adds
2. Fails a result no process judged
   1. GIVEN Developer has a check whose result is marked reused
      1. WHEN fitness runs it
         1. THEN the run is red naming the check
         2. THEN it says why every run judges afresh
         3. THEN it names the next step
3. Refuses a report that proves no run
   1. GIVEN Developer has a `--json` report whose check has no process start
      1. WHEN fitness perf reads it
         1. THEN it is red naming the check
4. Saves the timings perf-vs-main judges
   1. GIVEN Developer has a pull request in fitness-runner
      1. WHEN the speed job times main's runner against the pull request's
         1. THEN it times the two sides by turns
         2. THEN it saves each run's report
         3. THEN it refuses a report that does not prove each check ran afresh
         4. THEN it runs perf-vs-main over the reports once the pinned checks hold it
5. Records the budgets in CI
   1. GIVEN Developer has a CI job with a slow check
      1. WHEN fitness runs there
         1. THEN the `--json` report records its budget
         2. THEN the run stays green
6. Judges each test of a test runner
   1. GIVEN Developer has a slow test runner
      1. WHEN fitness runs locally
         1. THEN only a test past its own budget counts as slow
         2. THEN it names a runner that times no test
7. Times tool calls apart
   1. GIVEN Developer has a check that waits on tool calls
      1. WHEN fitness runs it with `--json`
         1. THEN the report times each call by program
         2. THEN the check's own CPU leaves the calls out
