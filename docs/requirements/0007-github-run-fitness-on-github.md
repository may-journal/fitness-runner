# 0007 Run Fitness on GitHub

## Why

My repo's Actions run fitness on every change, keep issues honest, and merge ready pull requests without a hand click. Each step that does real work calls a typed `fitness-ci` subcommand from the bundle, so a typo fails before a run (0008.7).

## Measurement

events whose workflow judged or acted on them

-

events

## Requirements

1. Judges changes before the full scan
   1. GIVEN Developer has a pull request
      1. WHEN GitHub Actions runs fitness
         1. THEN its changes are judged first
         2. THEN a full scan judges the rest
         3. THEN SwiftLint is chosen without hashing the checkout
2. Installs checks on the right runner
   1. GIVEN Developer has the shared workflows
      1. WHEN a repo's Actions run fitness
         1. THEN they install pinned checks per runner from cache
         2. THEN they show a bill I can read
         3. THEN pr-check installs a just-pushed head from GitHub
         4. THEN SHA-pinned installs survive outages without false warnings
3. Keeps unfinished issues open
   1. GIVEN Developer has an unfinished issue
      1. WHEN it or a child closes
         1. THEN it stays or comes back open
4. Closes a finished parent
   1. GIVEN Developer has a parent issue
      1. WHEN its last child closes as completed
         1. THEN the parent closes
5. Points a repeat to the first issue
   1. GIVEN Developer has an issue repeating an older one
      1. WHEN dupe-check judges it
         1. THEN it points to the first issue once
6. Merges a ready pull request
   1. GIVEN Developer has a ready or approved PR
      1. WHEN Auto-merge runs
         1. THEN it merges or comments why it waits
         2. THEN a stack merges once its last running check passes
         3. THEN a late or cancelled duplicate holds no stack back
         4. THEN a stack listed only under stacks merges
7. Approves only a lone dependency change
   1. GIVEN Developer has a green release or dependency PR
      1. WHEN an approve workflow runs
         1. THEN it approves only one that changes nothing else
         2. THEN a file its base lacks reads as empty
         3. THEN only Dependabot's PR merges by itself
         4. THEN minor engine bumps are approved
8. Completes a Dependabot pull request
   1. GIVEN Developer has a Dependabot PR
      1. WHEN dependabot-pr runs
         1. THEN it completes the title for pr-check
         2. THEN it completes the body for pr-check
         3. THEN it completes the changelog entry for pr-check
