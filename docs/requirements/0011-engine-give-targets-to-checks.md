# 0011 Give Targets To Checks

## Why

A rule about an agent's commands or an issue's title lives in a check, so the runner only hands each one its input.

## Measurement

Bash commands or issues that reach every check declaring their target

-

Bash commands or issues

## Requirements

1. Gives each Bash command to the checks that declare it
   1. GIVEN Developer has a repo with a check declaring the `bash-command` target
      1. WHEN Claude is about to run a Bash command
         1. THEN the Claude hook denies a command the check fails with its finding
         2. THEN the check reads the command with its cwd as JSON
         3. THEN a command it passes runs with no word from the hook
         4. THEN a check that finds every JSON file never gets the command
2. Gives each issue's title with its labels to the checks that declare it
   1. GIVEN Developer has a repo with a check declaring the `issue` target
      1. WHEN issue-check judges an issue
         1. THEN the verdict holds the check's finding on the title or labels
         2. THEN an issue with no kind label fails only while a finding stands
         3. THEN a title edit alone is judged
         4. THEN plan-check skips a title edit alone
