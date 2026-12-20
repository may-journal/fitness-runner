# 0006 Judge Text Before and After It Posts

## Why

A comment or body that breaks the rules is caught before it posts. On GitHub, each one shows one verdict saying what to fix.

## Measurement

posted comments and bodies that meet the rules

-

posted comments and bodies

## Requirements

1. Judges a draft text
   1. GIVEN Developer has a draft text
      1. WHEN I run fitness with `--blob` or `comment-check` on it
         1. THEN the text's checks judge it
         2. THEN the exit code says whether it passes
2. Denies a red post from Claude
   1. GIVEN Developer has Claude drafting a post in a fitness repo
      1. WHEN Claude tries posting it
         1. THEN a red comment or body is denied with its findings
3. Replies once to a comment
   1. GIVEN Developer has a comment on GitHub
      1. WHEN comment-check judges it
         1. THEN it replies once saying what to fix
         2. THEN it updates the reply once fixed
         3. THEN a burst ends in one run judging each comment
         4. THEN it says why no check could run
4. Shows one Plan verdict
   1. GIVEN Developer has a Plan
      1. WHEN plan-check judges it
         1. THEN it shows one verdict
         2. THEN it shows one label
         3. THEN an edit rewrites its last run
5. Shows one issue verdict
   1. GIVEN Developer has a labeled issue
      1. WHEN issue-check judges it
         1. THEN one current verdict applies its kind's rules
         2. THEN a listed cross-repo issue counts by its parent
         3. THEN an unreadable listed issue is info or a finding
         4. THEN a closed sub-issue rejudges its parent
6. Passes a ready PR
   1. GIVEN Developer has a PR
      1. WHEN pr-check judges it
         1. THEN it passes only if the title is ready
         2. THEN it passes only if the body is ready
         3. THEN it passes only if the closed issues are ready
         4. THEN unreachable GitHub is only info
7. Passes one new changelog entry
   1. GIVEN Developer has a PR
      1. WHEN pr-check judges its changelog entry
         1. THEN it passes at most one new entry of its own the body links
         2. THEN in Actions it rereads files after GitHub was busy
         3. THEN a push counts only files past its base
         4. THEN a rebased stack counts from the base it holds
