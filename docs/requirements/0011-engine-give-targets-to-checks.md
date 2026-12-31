# 0011 Give Targets To Checks

## Why

A rule about an agent's commands or posts lives in a check, so the runner only hands each one its input.

## Measurement

Bash commands, posts or issues that reach every check declaring their target

-

Bash commands, posts or issues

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
3. Gives each GitHub post to the checks that declare it
   1. GIVEN Developer has a repo with a check declaring the `post` target
      1. WHEN Claude is about to post on GitHub
         1. THEN the Claude hook denies a post the check fails with its finding
         2. THEN the check reads the repo the post goes to
         3. THEN it reads a title or release notes sent alone
         4. THEN text the shell builds is marked unread
4. Gives each post on GitHub to the same checks
   1. GIVEN Developer has a repo with a check declaring the `post` target
      1. WHEN GitHub Actions judges an issue or PR or comment
         1. THEN the check reads an issue's title with its body
         2. THEN it reads a comment
