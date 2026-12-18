# 0019 Score Fitness Against Past Bugs

## Why

Each fitness release shows how many real past bugs its checks would have stopped, so I can tell whether a check pays off.

## Measurement

verified past bugs at least one check caught

-

verified past bugs

## Requirements

1. Builds a bug set from fix history
   1. GIVEN Developer has a repo whose history holds a fix PR with the PR that caused it
      1. WHEN I run `sh scripts/bug-set.sh build`
         1. THEN the set pairs the fix with its causing PR as a candidate
      2. WHEN I run it again after I mark the pair verified
         1. THEN the set keeps the pair verified with its note
      3. WHEN I mark verified a pair whose cause the build did not find
         1. THEN it refuses the verdict until I name the causing commit
2. Scores fitness against the set
   1. GIVEN Developer has a verified bug set with a fitness build
      1. WHEN I run `sh scripts/bug-set.sh score`
         1. THEN the result lists each check that failed at the cause
         2. THEN it counts as caught only such a check that passed at the cause's parent
         3. THEN it records that the fix's own tests fail at the cause
         4. THEN its file holds each check score on a line of its own
      2. WHEN fitness cannot judge a pair
         1. THEN the pair's result keeps why with no checks
3. Says a repo has enough fixes
   1. GIVEN Developer has a repo whose history holds 20 fix PRs
      1. WHEN I run `sh scripts/bug-set.sh qualify`
         1. THEN it says the repo has enough fixes for a bug set
         2. THEN a build of its set holds a pair for each fix
4. Refuses a repo with too few fixes
   1. GIVEN Developer has a repo whose history holds 19 fix PRs
      1. WHEN I run `sh scripts/bug-set.sh qualify`
         1. THEN it fails with the 20 fixes a bug set needs
5. Keeps each set in its own repo
   1. GIVEN Developer has a repo
      1. WHEN I build its set into a file outside the repo
         1. THEN it refuses to write the set
6. Rolls up scores across repos
   1. GIVEN Developer has the scores of two repos' bug sets
      1. WHEN I run `sh scripts/bug-set.sh rollup` on them
         1. THEN it sums each check's caught bugs over both
         2. THEN it leaves out every repo name
         3. THEN it leaves out every PR number
