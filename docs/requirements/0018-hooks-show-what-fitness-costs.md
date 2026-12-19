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
      5. WHEN the repo's `.fitnessrc.json` sets the `hookLog` keys
         1. THEN the log sits in their folder
         2. THEN the log rotates at their size
         3. THEN the log sizes each message by their characters per token
         4. THEN the log times only their wait commands
2. Prints what each check cost
   1. GIVEN Developer has a hook log of priced sessions beside unknown or older ones
      1. WHEN I run `fitness hook-cost`
         1. THEN it prints a row per check of its blocks' tokens with their time
         2. THEN it prints fitness's share of the priced sessions' tokens with their time
         3. THEN it prints the wait commands' time on its own line
         4. THEN it counts a session with no prices as unknown
      2. WHEN I run it with `--days=30 --json`
         1. THEN it prints the same rows for 30 days as JSON
      3. WHEN `.fitnessrc.json` sets the `hookLog` window with token prices
         1. THEN it reads that window
         2. THEN it prints each check's fix cost in dollars
         3. THEN `--days` still sets the window
         4. THEN its JSON holds the same dollars
