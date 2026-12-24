# when

Reads the dates and times users give flags such as `--since`, `--from` and `--to`, in local time.

The words are read in English and in French (`tomorrow` or `demain`, `friday` or `vendredi`, `in 2h` or `dans 2h`, `3d` or `3j`, `17:30` or `17h30`), whatever the language of bp, so that a script works for everyone.

## Usage

```go
since, err := when.Parse(cmd.String("since"), time.Now(), true) // 7d: seven days ago
at, timed, err := when.Moment("tomorrow 9:00", time.Now())       // a reminder's time
day := when.Day(time.Now())                                      // midnight today
```

| Function     | Does                                                                                                                                                                                                                                                                                 |
|--------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Parse`      | `2026-12-01`, `2026-12-01T09:30` or `2026-12-01 09:30`, RFC 3339; `today`, `yesterday`, `tomorrow`, `now`; a weekday: its last one when `past`, else its next one; offsets `+2h`, `-3d`, `1w`, `90m`, back in time when unsigned and `past` (`--since 7d`)                                                                                   |
| `DueDay`     | Midnight of the day something is due: `Parse`, but `2h`, `90m` and `2s` are refused (`2s` would be today, for a French speaker who means two weeks)                                                                                                                                  |
| `Moment`     | When something is due later (a reminder), and whether a time of day was given: `in 2h`, `+90m`; a day (`2026-12-24`, `today`, `tomorrow`, `friday` or `fri`: its next one) then maybe a time (`tomorrow 9:00`, `2026-12-24T08:00`); a time alone (`17:30`: today's, else tomorrow's) |
| `On`         | `Moment`, but a time alone is that of the day given: the end of an event, or its new time                                                                                                                                                                                            |
| `Day`        | Midnight of a time's day                                                                                                                                                                                                                                                             |
| `LocalZone`  | The IANA name of the local time zone: `TZ`, else where `/etc/localtime` links; empty when unknown                                                                                                                                                                                    |
| `ErrInvalid` | What `Parse` and `Moment` return for anything else                                                                                                                                                                                                                                   |

## Dependencies

None.
