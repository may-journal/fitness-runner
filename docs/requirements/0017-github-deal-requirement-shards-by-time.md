# 0017 Deal Requirement Shards by Time

## Why

A release waits on the slowest of the two requirement shards, so both must take about as long.

## Measurement

shard pairs whose slowest shard is within 20% of the fastest

-

shard pairs

## Requirements

1. Deals the shards by recorded seconds
   1. GIVEN Developer has recorded CI times for each requirement test
      1. WHEN CI deals the tests into two shards
         1. THEN each test runs in one shard
         2. THEN the slowest shard is within 20% of the fastest
         3. THEN a test with no seconds weighs their mean
         4. THEN a test whose longest case outlasts the others' share runs alone
2. Prints each test's seconds
   1. GIVEN Developer has a shard where one test fails beside one that passes
      1. WHEN the shard runs in CI
         1. THEN it prints only the failing test's output
         2. THEN it prints each test's seconds
3. Writes the seconds back from CI
   1. GIVEN Developer has the logs of a run's shards
      1. WHEN Developer reads them back
         1. THEN the times file keeps each test's mean share of its shards' wall time
         2. THEN a test no log names keeps its row
         3. THEN a row that a failing test printed stays out
