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
      1. WHEN I run `sh scripts/bug-set.sh build --set=<file>`
         1. THEN the set pairs the fix with its causing PR as a candidate
         2. THEN only the file I name holds the set
      2. WHEN I run it again after I mark the pair verified
         1. THEN the set keeps the pair verified with its note
      3. WHEN I mark verified a pair whose cause the build did not find
         1. THEN it refuses the verdict until I name the causing commit
2. Scores fitness against the set
   1. GIVEN Developer has a verified bug set with a fitness build
      1. WHEN I run `sh scripts/bug-set.sh score --set=<file> --out=<file>`
         1. THEN the result lists each check that failed at the cause
         2. THEN it counts as caught only such a check that passed at the cause's parent
         3. THEN it records that the fix's own tests fail at the cause
         4. THEN only the file I name holds the score with each check on a line of its own
      2. WHEN fitness cannot judge a pair
         1. THEN the pair's result keeps why with no checks
3. Documents its own use
   1. GIVEN Developer has the script
      1. WHEN I read its header
         1. THEN it names each subcommand with its flags
4. Turns off for a repo
   1. GIVEN Developer has a repo whose `.fitnessrc.json` sets `bugSet.enabled` to false
      1. WHEN I run any subcommand of `sh scripts/bug-set.sh`
         1. THEN it stops with one line that says how to enable bug sets
