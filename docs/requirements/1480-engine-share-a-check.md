# 1480 Share a Repo's Own Check

## Why

A check I wrote for my repo reaches every repo, and nothing leaves my machine by accident.

## Measurement

shared checks that passed every guard before they left the machine

-

shared checks

## Requirements

1. Surveys the repo's own checks
   1. GIVEN Developer has local checks
      1. WHEN `fitness share` runs
         1. THEN it groups them by what sharing takes
         2. THEN a ready one shows its command
         3. THEN a duplicate names its shared check
         4. THEN it posts nothing
      2. WHEN `--try` names another local repo
         1. THEN it names the copies
         2. THEN it counts the findings
2. Sends only through your fork
   1. GIVEN AI agent has a ready check
      1. WHEN main's config names no fork
         1. THEN it fails
         2. THEN nothing is sent
      2. WHEN the config names a fork
         1. THEN it goes there alone
         2. THEN a draft PR closes a new Plan
         3. THEN it fits there
3. Asks before it sends
   1. GIVEN Developer has a ready check
      1. WHEN no one says yes
         1. THEN it shows what it would send
         2. THEN it sends nothing
4. Keeps private names private
   1. GIVEN Developer has a private repo's check
      1. WHEN Developer shares it
         1. THEN it fails naming each line
         2. THEN it sends nothing
      2. WHEN git does not track a file
         1. THEN it stays here
      3. WHEN its folder holds a link
         1. THEN it fails naming the link
      4. WHEN it names common files
         1. THEN it goes through
5. Starts a script's port
   1. GIVEN Developer has a script check
      1. WHEN Developer shares it
         1. THEN it writes a Go outline beside it
         2. THEN it sends nothing
      2. WHEN the port fails its tests
         1. THEN it fails naming the test
      3. WHEN the repo has requirement docs
         1. THEN it writes a doc
         2. THEN `packages` lists the check
6. Runs the shared check instead
   1. GIVEN Developer has org policy
      1. WHEN a local check takes its name
         1. THEN the shared check runs
         2. THEN it names the folder to delete
7. Explains itself
   1. GIVEN Developer has local checks
      1. WHEN `--json` asks for them
         1. THEN stdout holds JSON with scores plus paths
      2. WHEN `--help` runs
         1. THEN it shows an example plus the docs
