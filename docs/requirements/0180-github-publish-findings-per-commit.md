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
         1. THEN one page named for the job holds both checks' findings drawn or worded
         2. THEN the page is tied to the head commit the job judged
         3. THEN the job summary links the page
         4. THEN no comment repeats it
      2. WHEN a later run finishes clean on that commit or a newer one
         1. THEN the page says its commit has no findings
         2. THEN the page lists each check's result
      3. WHEN the PR's first run finishes clean
         1. THEN it publishes that page too
      4. WHEN a run that judged nothing ends
         1. THEN the page stays as it was
         2. THEN the comment stays as it was
      5. WHEN a late run judged an older commit than the PR's head
         1. THEN the newer commit's page still shows
         2. THEN the newer commit's comment still shows
      6. WHEN a job fails with no finding to draw
         1. THEN the page says so with a link to the run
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
