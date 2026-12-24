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
         1. THEN a job needing no other job tags it
         2. THEN that job uses no Go
         3. THEN the summary times merge to tag
         4. THEN a tag past 15 s warns
2. Opens release PRs after the suite
   1. GIVEN Developer has pushed another commit to main
      1. WHEN main CI runs
         1. THEN Release Please runs after the suite
3. Publishes what the release PR tested
   1. GIVEN Developer has a passing release PR
      1. WHEN its merge is tagged
         1. THEN the tag finds that run by tree
         2. THEN it builds nothing
         3. THEN the published checksums match
         4. THEN no fork's copy is published
4. Builds a release PR as published
   1. GIVEN Developer has an open release PR
      1. WHEN its CI runs
         1. THEN it builds the release version
         2. THEN only a passing run keeps its files
      2. WHEN main moves
         1. THEN main merges into the PR
5. Stops a tag with no tested build
   1. GIVEN Developer has a tag no passing run built
      1. WHEN the release runs
         1. THEN it fails saying why
6. Publishes then promotes in one job
   1. GIVEN Developer has tested release files
      1. WHEN the tag's release runs
         1. THEN one Go-free job publishes attested files
         2. THEN it checks each downloaded hash
         3. THEN a bad hash stops promotion
         4. THEN its summary times each step
7. Retries a published download
   1. GIVEN Developer has a download hitting a 5xx or drop
      1. WHEN the release checks its files
         1. THEN it tries again
8. Logs each thing once
   1. GIVEN Developer has a repo pinning the bundle
      1. WHEN fitness installs it
         1. THEN it prints one summary line
         2. THEN it names only a retried or crawling or failed download
      2. WHEN CI fills its cache
         1. THEN `fitness prefetch` replaces smoke
         2. THEN it checks out no history
         3. THEN silence skips only its hooks' downloads
