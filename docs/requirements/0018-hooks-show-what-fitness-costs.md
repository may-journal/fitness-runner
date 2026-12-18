# 0018 Show What Fitness Costs

## Why

Each fitness block costs Claude tokens and time, so I can see which checks pay off.

## Measurement

fitness blocks the hook log prices in tokens and time

-

fitness blocks

## Requirements

1. Prices each block and session
   1. GIVEN Developer works with Claude Code in a fitness repo
      1. WHEN a session with a block ends
         1. THEN the log names each block's checks with its message size
         2. THEN the log prices the session in tokens with its wall time
         3. THEN the log times its waits on GitHub
         4. THEN the log prices each block until its tool or stop is allowed again
      2. WHEN a session whose transcript is unreadable ends
         1. THEN the log leaves out the transcript's prices
      3. WHEN a stop another hook blocked comes again
         1. THEN the log counts no fitness run for it
      4. WHEN a block comes before an earlier block is fixed
         1. THEN the log prices the earlier block only up to the new one
2. Prints what each check cost
   1. GIVEN Developer has a hook log of priced sessions beside unknown or older ones
      1. WHEN I run `fitness hook-cost`
         1. THEN it prints a row per check of its blocks' tokens with their time
         2. THEN it prints fitness's share of the priced sessions' tokens with their time
         3. THEN it prints the wait commands' time on its own line
         4. THEN it counts a session with no prices as unknown
      2. WHEN I run it with `--days=30 --json`
         1. THEN it prints the same rows for 30 days as JSON
3. Keeps each block under its budget
   1. GIVEN Developer works with Claude Code in a fitness repo
      1. WHEN Claude stops on any check's failing example
         1. THEN the block stays within the default `blockBudgetTokens`
         2. THEN an example that needs no setup blocks the stop
      2. WHEN a block runs past the repo's `blockBudgetTokens`
         1. THEN the block keeps its first findings
         2. THEN the block keeps its closing line
         3. THEN the block says how many lines it left out
