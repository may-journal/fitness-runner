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
         2. THEN a finding passes
         3. THEN an answer to a person passes
         4. THEN a review comment passes
