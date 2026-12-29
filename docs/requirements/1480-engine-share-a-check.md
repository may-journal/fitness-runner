# 1480 Share a Repo's Own Check

## Why

A check I wrote for my repo reaches every repo, and nothing leaves my machine by accident.

## Measurement

shared checks that passed every guard before they left the machine

-

shared checks

## Requirements

1. Surveys the repo's own checks
   1. GIVEN Developer has checks of the repo's own
      1. WHEN `fitness share` runs
         1. THEN it shows what sharing each one takes
         2. THEN it names the closest shared checks
         3. THEN it names each fixed path
         4. THEN it posts nothing
      2. WHEN `--try` names another local repo
         1. THEN it names the copies there
         2. THEN it counts the findings there
2. Sends only through the author's fork
   1. GIVEN AI agent has a check ready to share
      1. WHEN the main branch's config names no fork of the checks repo
         1. THEN the command fails
         2. THEN nothing leaves the machine
      2. WHEN the config names a fork
         1. THEN the check goes to that fork alone
         2. THEN a draft pull request opens that closes a new Plan
3. Asks before it sends
   1. GIVEN Developer has a check ready to share
      1. WHEN no one says yes
         1. THEN it shows what it would send
         2. THEN it sends nothing
4. Keeps a private repo's names private
   1. GIVEN Developer has a check that names something private
      1. WHEN Developer shares it
         1. THEN the command fails naming each line
         2. THEN it sends nothing
      2. WHEN git does not track a file beside the check
         1. THEN that file stays on the machine
      3. WHEN the check's folder holds a link
         1. THEN the command fails naming the link
5. Starts a script's port
   1. GIVEN Developer has a script check
      1. WHEN Developer shares it
         1. THEN it writes a Go outline beside the script
         2. THEN it sends nothing
      2. WHEN the port does not pass its tests
         1. THEN the command fails naming the test
6. Runs the shared check once every repo has it
   1. GIVEN Developer has org policy
      1. WHEN a check of the repo's own has a shared check's name
         1. THEN the shared check runs
         2. THEN the run names the folder to delete
