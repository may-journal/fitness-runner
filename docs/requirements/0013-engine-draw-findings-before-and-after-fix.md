# 0013 Draw Findings Before and After Fix

## Why

A failing run draws each flagged file before and after `--fix`, beside the rule that flagged each part.

## Measurement

failed checks with findings whose page the run keeps

-

failed checks with findings

## Requirements

1. Tints each finding's lines in the before view
   1. GIVEN Developer has the go-complexity README that readme-dedupe flags in two sections plus one line
      1. WHEN Developer runs `fitness view readme-dedupe`
         1. THEN lines 9 to 20 are tinted under "holds a heading no check needs"
         2. THEN lines 21 to 25 are tinted under "holds a heading no check needs"
         3. THEN line 32 is tinted under "holds text"
         4. THEN the page needs no network or script
2. Shows the file as `--fix` leaves it
   1. GIVEN Developer has the same README
      1. WHEN Developer runs `fitness view` on a check that flags it
         1. THEN the after view equals the `--fix` output
         2. THEN a check with no `--fix` shows before only
      2. WHEN Developer runs it on a check whose finding names no file
         1. THEN the page lists the finding in words
         2. THEN the run's record keeps the finding
3. Keeps each failed check's page in CI
   1. GIVEN Developer has a CI job whose suite failed a check with findings
      1. WHEN the fitness-reports action runs
         1. THEN it draws the check's page into the reports
         2. THEN the job summary names the page beside the reports link
4. Links each failed check's page from the pull request
   1. GIVEN Developer has a pull request whose CI kept findings pages it could not publish
      1. WHEN the fitness-reports action runs
         1. THEN one comment links each failed check's page once
         2. THEN a later run that finishes its checks edits that comment in place
         3. THEN a run with no page posts no comment
