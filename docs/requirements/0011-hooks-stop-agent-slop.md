# 0011 Stop Agent Slop

## Why

Throwaway scripts or mislabeled issues stop at a check, so I never catch them in review.

## Measurement

throwaway scripts or mislabeled issues a check stopped

-

throwaway scripts or mislabeled issues

## Requirements

1. Refuses a throwaway script from Claude
   1. GIVEN Developer works with Claude Code in a fitness repo
      1. WHEN Claude runs inline interpreter code or writes a script outside `scripts/`
         1. THEN the call is denied with why plus the next step
2. Tunes what counts as a throwaway script
   1. GIVEN Developer has `claudeHook` keys in `.fitnessrc.json`
      1. WHEN Claude runs a Bash call
         1. THEN its keys decide which calls count as throwaway scripts
3. Fails a mislabeled kind issue
   1. GIVEN Developer has an issue whose title prefix disagrees with its kind label
      1. WHEN issue-check judges it
         1. THEN it fails with why plus the next step
         2. THEN a title-only edit gets judged too
4. Maps title prefixes to kind labels
   1. GIVEN Developer has `issueKinds` in `.fitnessrc.json`
      1. WHEN issue-check judges an issue
         1. THEN the key adds a title prefix for a label
         2. THEN an empty label drops a prefix
