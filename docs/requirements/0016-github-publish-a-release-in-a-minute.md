# 0016 Publish a Release in a Minute

## Why

A merged release PR reaches every repo within a minute, since the tag publishes what the release PR already built and tested.

## Measurement

releases promoted within 60 s of their release PR merging

-

releases

## Requirements

1. Tags a merged release at once
   1. GIVEN Developer has merged a release PR
      1. WHEN main CI runs
         1. THEN a job that needs no other job tags the release
         2. THEN that job sets up no Go
         3. THEN the run summary shows the seconds from merge to tag
         4. THEN a tag later than 15 s warns
2. Opens release PRs after the suite
   1. GIVEN Developer has pushed any other commit to main
      1. WHEN main CI runs
         1. THEN Release Please runs after the fitness suite
