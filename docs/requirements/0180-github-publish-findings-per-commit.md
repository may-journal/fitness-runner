# 0180 Publish Findings per Commit

## Why

A reviewer opens a commit's findings with its eval scores on the PR, with no zip to download.

## Measurement

PR commits whose findings opened from the Artifacts tab

-

PR commits with findings

## Requirements

1. Publishes a job's findings on its PR
   1. GIVEN Developer has a PR whose fitness job failed two checks with findings
      1. WHEN the job publishes its findings
         1. THEN one page named for the job holds both checks' findings
         2. THEN the page is tied to the head commit the job judged
         3. THEN the job summary links the page
         4. THEN no comment repeats it
      2. WHEN a later run on that commit finds nothing
         1. THEN the page says so
2. Falls back when GitHub refuses the page
   1. GIVEN Developer has a job whose token only reads
      1. WHEN the job publishes its findings
         1. THEN the job goes on with a notice
         2. THEN the comment links each findings page
3. Asks for no broader token
   1. GIVEN Developer has a repo that calls the shared workflows
      1. WHEN GitHub starts the suite
         1. THEN its token writes to pull requests with nothing broader
4. Publishes eval scores on a PR
   1. GIVEN Developer has the scores of two repos' bug sets
      1. WHEN I run `sh scripts/bug-set.sh publish`
         1. THEN one page named eval-scores holds their sum
         2. THEN the page is tied to the commit I name
         3. THEN the page names no scored repo or PR
      2. WHEN I leave out something it needs
         1. THEN it names what is missing
