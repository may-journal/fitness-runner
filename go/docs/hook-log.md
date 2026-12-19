# hook-log

`fitness claude-hook` logs each judged hook event, and each ended session's total, as JSON lines in `claude-hooks.jsonl`.

The `hookLog` keys of the repo's `.fitnessrc.json` say where the log sits and how it counts; `fitness docs config` has each key and its default. Past `hookLog.rotateBytes` the log moves to `claude-hooks.jsonl.old` and starts again. Writing the log never fails the hook.

## Event lines

Each judged event adds one line. So does a stop Claude Code marks active after a fitness block, as an allowed run with no checks:

| Field           | Meaning                                                                |
| --------------- | ---------------------------------------------------------------------- |
| `time`          | When the hook answered, in UTC.                                        |
| `session`       | Claude Code's session ID.                                              |
| `event`         | The hook event, such as `PostToolUse`, `PreToolUse` or `Stop`.         |
| `tool`          | The tool the event judged, such as `Write`; absent for a stop.         |
| `blocked`       | Whether the hook blocked or denied the event.                          |
| `failedChecks`  | How many checks failed.                                                |
| `findingLines`  | How many finding lines those checks printed.                           |
| `checks`        | The names of the failed checks; absent when none failed.               |
| `messageChars`  | Characters in the message Claude read; absent when it read none.       |
| `messageTokens` | That message's estimated tokens, one per `hookLog.charsPerToken` characters, rounded up. |
| `ms`            | How long the hook took.                                                |
| `error`         | Why the hook could not judge, cut to `hookLog.errorBytes`; absent on success. |

## Session totals

At SessionEnd the hook adds a line whose `event` is `SessionEnd`. It holds the session's judged events and reads the session's transcript, which Claude Code names in the hook's input. The line is written only for a session with a judged event, so other sessions cost no transcript read.

| Field    | Meaning                                                                                |
| -------- | -------------------------------------------------------------------------------------- |
| `hooks`  | Per event: `runs`, `blocks`, `failedChecks`, `findingLines` and `ms`.                  |
| `hookMs` | Time spent inside fitness hooks in the session.                                        |
| `tokens` | The session's `input`, `cacheCreation`, `cacheRead` and `output` tokens.               |
| `wallMs` | Time from the transcript's first line to its last, idle gaps included.                |
| `waitMs` | Time in the `hookLog.waitCommands`, overlaps counted once.                             |
| `fixes`  | One entry per block: what it cost until the next allowed run of the same event and tool. |

Each `fixes` entry holds the block's `time`, `event`, `tool` and `checks`. `ms` and `tokens` count to the next run the hook judged and allowed, where every edit tool counts as one tool. Without one, they count to the transcript's last line, and `allowed` is false. A SessionStart only adds context, so it has no entry.

Tokens come from the usage of each reply in the transcript, counted once per reply. A fix stops at the next block, so no reply counts in two fixes. A missing or unreadable transcript leaves out `tokens`, `wallMs`, `waitMs` and `fixes`.
