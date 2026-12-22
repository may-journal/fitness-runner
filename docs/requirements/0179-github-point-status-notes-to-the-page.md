# 0179 Point Status Notes to the Page

## Why

A PR's state lives on its status page, so its comments hold only what a person must read.

## Measurement

agent comments on PRs that are no status note

-

agent comments on PRs

## Requirements

1. Sends a status note to the page
   1. GIVEN Developer has an agent that comments on PRs
      1. WHEN comment-check judges its comment
         1. THEN a status note fails naming the page
         2. THEN a finding or a review comment passes
         3. THEN an answer to a person passes
         4. THEN the PR's one status comment passes
2. Keeps the status page current
   1. GIVEN Developer has an agent's PR
      1. WHEN pr-check judges it
         1. THEN a missing status page fails it
         2. THEN a page naming an older commit fails it
         3. THEN only its author's page counts
         4. THEN a PR by a person or older than the check's release needs none
3. Holds the status page to the comment rules
   1. GIVEN Developer has an agent's PR with a status page
      1. WHEN pr-check judges it
         1. THEN a long page fails it
         2. THEN a short reference fails it
         3. THEN a question fails it
4. Clears the check a new page answers
   1. GIVEN Developer has an agent's PR
      1. WHEN I run `fitness status publish`
         1. THEN only that PR's newest failed pr-check reruns
         2. THEN a refused rerun prints the command yet still publishes
