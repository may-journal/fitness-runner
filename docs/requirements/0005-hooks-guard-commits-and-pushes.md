# 0005 Guard Commits and Pushes

## Why

A commit or push that breaks the bar stops on my machine, and Claude fixes red work before it hands back.

## Measurement

commits and pushes the hooks judged before review

-

commits and pushes

## Requirements

1. Installs the shipped hooks
   1. GIVEN Developer has a clone without current hooks
      1. WHEN I run `fitness init` or commit
         1. THEN git runs shipped hooks on the pinned engine
2. Refuses a commit that breaks a check
   1. GIVEN Developer has the hooks
      1. WHEN I commit
         1. THEN commits breaking a check are refused with bad lines
3. Refuses a second issue link
   1. GIVEN Developer has a branch commit linking an issue
      1. WHEN I commit another link to it
         1. THEN the commit is refused
         2. THEN each issue shows one link
         3. THEN silence costs one probe
4. Gates pushes on a Plan or Bug
   1. GIVEN Developer has a feature branch with an open PR
      1. WHEN I push it
         1. THEN only another's approval passes it
         2. THEN refusals name each reason
         3. THEN an unfinished gate refuses it
5. Shows PR findings early
   1. GIVEN Developer has a branch with an open PR
      1. WHEN I run the suite or `branch-check`
         1. THEN its PR findings show before Actions runs
         2. THEN its Plan findings show before Actions runs
         3. THEN unreachable GitHub or missing base commits show info
         4. THEN each run reads its PR before its issues
6. Checks each pushed branch once
   1. GIVEN Developer has branches whose PRs a push names
      1. WHEN I push them
         1. THEN each pushed branch's PR is checked once
         2. THEN a bad one refuses the push
7. Shows Claude the red checks
   1. GIVEN Developer uses Claude Code in a fitness repo
      1. WHEN Claude edits or stops or starts a session
         1. THEN it shows Claude the red checks
         2. THEN it logs in the cache folder named from its start
8. Runs the repo's own tests before a push
   1. GIVEN Developer has an executable `.githooks/pre-push.local`
      1. WHEN I push a branch
         1. THEN it runs after the shared checks
         2. THEN a failing one refuses the push
      2. WHEN I push only a branch deletion
         1. THEN it does not run
