# 0007 Run Fitness on GitHub

## Why

My repo's Actions run fitness on every change, keep issues honest, and merge ready pull requests without a hand click. Each step that does real work calls a typed `fitness-ci` subcommand from the bundle, so a typo fails before a run (0008.7).

## Measurement

events whose workflow judged or acted on them

-

events

## Requirements

1. Judges changes before the full scan
   1. GIVEN Developer has a PR
      1. WHEN Actions runs fitness
         1. THEN its changes are judged first
         2. THEN a full scan judges the rest
         3. THEN SwiftLint is chosen without hashing the checkout
2. Runs jobs on the right runner
   1. GIVEN Developer has the shared workflows
      1. WHEN Actions run fitness
         1. THEN they install pinned checks per runner from cache
         2. THEN they show a readable bill
         3. THEN pr-check installs a just-pushed head
         4. THEN installs survive outages or slow downloads without false warnings
      2. WHEN a private repo's job starts
         1. THEN it uses the org runner
         2. THEN it downloads each version once
         3. THEN it hash-checks that copy every use
3. Keeps unfinished issues open
   1. GIVEN Developer has an unfinished issue
      1. WHEN it or a child closes
         1. THEN it stays or reopens
4. Closes a finished parent
   1. GIVEN Developer has a parent issue
      1. WHEN its last child completes
         1. THEN the parent closes
5. Points a repeat to the first issue
   1. GIVEN Developer has an issue repeating another
      1. WHEN dupe-check judges it
         1. THEN it names the first issue once
6. Merges a ready PR
   1. GIVEN Developer has a ready or approved PR
      1. WHEN Auto-merge runs
         1. THEN it merges or comments why it waits
         2. THEN a stack merges after its last check
         3. THEN no duplicate or status job blocks a stack
         4. THEN a stack listed only under stacks merges
7. Approves only a lone dependency change
   1. GIVEN Developer has a green release or dependency PR
      1. WHEN an approve workflow runs
         1. THEN it approves only one that changes nothing else
         2. THEN a file its base lacks reads empty
         3. THEN only Dependabot's PR merges itself
         4. THEN minor engine bumps are approved
8. Completes a Dependabot PR
   1. GIVEN Developer has a Dependabot PR
      1. WHEN dependabot-pr runs
         1. THEN it completes the title
         2. THEN it completes the body
         3. THEN it completes the changelog entry
