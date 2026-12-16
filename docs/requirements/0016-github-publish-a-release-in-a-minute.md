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
3. Publishes what the release PR tested
   1. GIVEN Developer has a release PR whose CI passed
      1. WHEN its merge is tagged
         1. THEN the tag finds that run by its tree
         2. THEN the tag publishes those files without building
         3. THEN the published checksums match the PR's build
         4. THEN a fork's copy under that name is never published
4. Builds a release PR as its tag publishes it
   1. GIVEN Developer has an open release PR
      1. WHEN its CI runs
         1. THEN it builds the bundle with the release version
         2. THEN only a run whose smoke AND requirement tests pass keeps the files
      2. WHEN main moves
         1. THEN main merges into the PR so its CI runs again
5. Stops a tag with no tested build
   1. GIVEN Developer has a tag whose tree no passing run built
      1. WHEN the release runs
         1. THEN it fails saying why
