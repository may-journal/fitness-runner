# 0020 Run Checks from a Bundle

## Why

A run downloads one file and starts one process for many checks, from a bundle any repo releases.

## Measurement

runs whose bundled checks ran in one process from one verified download

-

runs that named a bundle

## Requirements

1. Builds a bundle
   1. GIVEN Developer has a Go module of check programs
      1. WHEN I run `fitness bundle`
         1. THEN each platform gets one archive with its SHA-256 file
         2. THEN each archive holds one program with an index of its checks
         3. THEN the index gives each check's name with its file patterns
         4. THEN the index gives each check's stage
2. Runs a bundle program
   1. GIVEN Developer has a built bundle
      1. WHEN I run its program
         1. THEN it runs one check by name
         2. THEN it runs named checks in one process with their own arguments
         3. THEN what a check prints stays out of the results
         4. THEN a check that reads a body from stdin finds none there
3. Runs a bundle's checks in one process
   1. GIVEN Developer has a repo naming a bundle by its releases repo with its version
      1. WHEN I run fitness twice
         1. THEN the bundle downloads once with the run's token
         2. THEN a bundle that does not match its SHA-256 never runs
         3. THEN its checks run in one process
         4. THEN each check gives the result it gives alone
4. Names a crash in a bundle
   1. GIVEN Developer has a repo naming a bundle
   2. GIVEN one of its checks crashes the process
      1. WHEN I run fitness
         1. THEN each check left without a result runs again alone
         2. THEN the crashing check's row names the crash
