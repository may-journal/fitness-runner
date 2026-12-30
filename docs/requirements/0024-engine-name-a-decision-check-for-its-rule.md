# 0024 Name a Decision's Check for Its Rule

## Why

The name of a check tells me what it guards, even when it proves an architecture decision.

## Measurement

checks linking an ADR issue that the runner treats as a decision's

-

checks linking an ADR issue

## Requirements

1. Knows a decision's check by its link
   1. GIVEN Developer has a check whose README links an ADR issue on a line of its own
      1. WHEN that check passes having judged no files
         1. THEN the run fails it as a broken scan
      2. WHEN the README says the decision is superseded
         1. THEN the folder needs no program
      3. WHEN `fitness share` runs
         1. THEN it shows the check as tied to this repo
2. Keeps other checks as they were
   1. GIVEN Developer has a check whose README links an issue that is no ADR
      1. WHEN that check judges no files
         1. THEN the run stays green
3. Reads the older name
   1. GIVEN Developer has a check in an `adr-NNNN` folder
      1. WHEN that check judges no files
         1. THEN the run still fails it as a broken scan
