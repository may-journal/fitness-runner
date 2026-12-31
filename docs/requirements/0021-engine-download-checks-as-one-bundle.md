# 0021 Download Checks as One Bundle

## Why

Every run downloads fitness's own checks as one file and runs them in one process, with nothing to set.

## Measurement

runs whose checks came from one verified bundle download, or from a cached bundle

-

runs whose release index lists a bundle

## Requirements

1. Downloads the bundle once
   1. GIVEN Developer has a repo pinning the bundle with `"*"`
   2. GIVEN the release index lists a bundle
   3. GIVEN the cache is empty
      1. WHEN I run fitness twice
         1. THEN one verified bundle downloads
         2. THEN its checks run in one process
         3. THEN `fitness-check-<name>` runs that check from the bundle
2. Refuses a pin of one check
   1. GIVEN Developer has a repo pinning one check alone
   2. GIVEN the release index lists a bundle
      1. WHEN I run `fitness check-versions`
         1. THEN it fails naming the `v2` bundle pin to set
3. Reuses a restored bundle
   1. GIVEN Developer has a cache a CI job restored with the current bundle
      1. WHEN I run fitness
         1. THEN nothing downloads
         2. THEN the CI cache keys hold the bundle's version
4. Fails a major with no bundle
   1. GIVEN Developer has a repo pinning a major the bundle index lacks
      1. WHEN I prefetch its checks
         1. THEN it fails naming the majors the bundle has
         2. THEN no check downloads on its own
5. Names a newer major
   1. GIVEN Developer has a repo pinning a major
   2. GIVEN the release index lists a newer one
      1. WHEN I run fitness
         1. THEN one line names the newer major with the pin to set
         2. THEN that line never fails the run
         3. THEN an exact pin prints none
6. Defaults to the newest major
   1. GIVEN Developer has a repo with no pin
      1. WHEN I run fitness
         1. THEN it gets the newest `v2` bundle
         2. THEN fitness's own suite fails while that default is behind
         3. THEN a checks repo without `v2` gives its newest older major
