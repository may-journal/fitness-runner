# 0182 Keep One Review Page

## Why

A self-review's summary sits on one page of the PR, and pr-check stays red until each finding it lists is fixed or answered.

## Measurement

PRs that merge with no open finding on their review page

-

PRs with a review page

## Requirements

1. Publishes a self-review
   1. GIVEN Developer has a self-reviewed PR
      1. WHEN I run `fitness review publish`
         1. THEN one review page names the reviewed commit
         2. THEN it links each finding with its state
         3. THEN the findings stay review comments
         4. THEN an unreadable command line publishes nothing
2. Holds a PR with an open finding
   1. GIVEN Developer has a PR with a review page
      1. WHEN pr-check judges the PR
         1. THEN it fails while the page lists an open finding
         2. THEN it passes once a new page shows the finding fixed
         3. THEN it passes a PR opened before the check's release
