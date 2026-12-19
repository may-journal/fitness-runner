# 0019 Score Fitness Against Past Bugs

## Why

Each fitness release shows how many real past bugs its checks would have stopped, so I can tell whether a check pays off.

## Measurement

verified past bugs at least one check caught

-

verified past bugs

## Requirements

1. Builds a bug set from fix history
   1. GIVEN Developer has a repo with a fix PR with its cause
      1. WHEN I run `sh scripts/bug-set.sh build`
         1. THEN the set pairs the fix with its cause
      2. WHEN I build again after marking it verified
         1. THEN the pair stays verified with its note
      3. WHEN I verify a pair with no found cause
         1. THEN it refuses until I name the causing commit
2. Scores fitness against the set
   1. GIVEN Developer has a verified bug set with a fitness build
      1. WHEN I run `sh scripts/bug-set.sh score`
         1. THEN it lists each check that failed at the cause
         2. THEN it counts only a check that passed before the cause
         3. THEN it records whether the fix's tests fail at the cause
         4. THEN its file holds a line per check score
      2. WHEN fitness cannot judge a pair
         1. THEN the pair's result keeps why with no checks
3. Documents itself
   1. GIVEN Developer has the script
      1. WHEN I read its header
         1. THEN it names each subcommand
4. Says a repo has enough fixes
   1. GIVEN Developer has a repo with 20 fix PRs
      1. WHEN I run `sh scripts/bug-set.sh qualify`
         1. THEN it says the repo has enough fixes
         2. THEN its set pairs each fix
5. Refuses too few fixes
   1. GIVEN Developer has a repo with 19 fix PRs
      1. WHEN I run `sh scripts/bug-set.sh qualify`
         1. THEN it fails naming the 20 fixes needed
6. Keeps each set in its own repo
   1. GIVEN Developer has a repo
      1. WHEN I build its set into a file outside the repo
         1. THEN it refuses to write the set
7. Rolls up scores across repos
   1. GIVEN Developer has two repos' scores
      1. WHEN I run `sh scripts/bug-set.sh rollup`
         1. THEN it sums each check's caught bugs over both
         2. THEN it leaves out every repo name
         3. THEN it leaves out every PR number
      2. WHEN I roll up two fitness builds' scores
         1. THEN it refuses to mix the builds
