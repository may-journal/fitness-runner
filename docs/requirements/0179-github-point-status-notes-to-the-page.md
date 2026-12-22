# 0179 Point Status Notes to the Page

## Why

Fitness writes a PR's status, so its comments hold only what a person must read.

## Measurement

agent comments on PRs that are no status note

-

agent comments on PRs

## Requirements

1. Refuses an agent's status note
   1. GIVEN Developer has an agent that comments on PRs
      1. WHEN comment-check judges its comment
         1. THEN a status note fails since fitness writes the status
         2. THEN a finding or a review comment passes
         3. THEN an answer to a person passes
