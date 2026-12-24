# agenda

The events of the user's calendars over a day, a week or a month: read, said in words, and shown full screen by [`bp calendar`](../commands/calendar/README.md), and used by [`bp events`](../commands/events/README.md).

## Usage

```go
client := agenda.Client{St: st, WS: ws, R: refs.New(st, ws, c)}
from, to := agenda.Week.Range(day)
events, err := client.Events(ctx, from, to)
_, err = env.Run(ctx, agenda.New(ctx, env, client, agenda.Options{Span: agenda.Week, Day: day, Watch: true}))
```

| Function / type                                               | Does                                                                                                                                                 |
|---------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Client`, `Client.Events`, `Event`                            | Reads the events of the calendars the user shows, 4 calendars at once, by day then by time; an event in several calendars (an invitation) comes once |
| `Days`, `When`                                                | The first and last day of an event, and its day and hours in words, in local time; the days of an all-day event are the same in every time zone      |
| `Client.CalendarEvents`                                       | The events of one calendar                                                                                                                           |
| `Repeats`, `WeekdayCode`                                      | A repeat rule in words when it is a simple one; the code of a day in a rule                                                                          |
| `Invited`, `Person`, `Clean`                                  | The people invited with their answers; a member by name; a text without what drives a terminal                                                       |
| `CompleteEvents`                                              | Completion: the events of the next 30 days, by id                                                                                                    |
| `Title`, `Place`, `State`, `Answer`                           | What an event says: its title (busy when it is hidden), where, whether it is cancelled, tentative or answered                                        |
| `Span` (`Day`, `Week`, `Month`), `Span.Range`, `Move`, `Name` | The days around one, the same day one span later, and what to call it; weeks start on Monday                                                         |
| `View`, `New`, `Options`                                      | The full-screen agenda                                                                                                                               |

| Keys          | Do                                                                                         |
|---------------|--------------------------------------------------------------------------------------------|
| `d`, `w`, `m` | A day, a week (the list of their events) or a month (a grid)                               |
| `n`, `p`, `t` | The next and previous one, today; Left and Right too, but in a month                       |
| Up, Down      | Select an event; in a month, the arrows select a day                                       |
| Enter         | Shows the event: who is invited, their answers, its description; in a month, opens the day |
| `o`, `r`, `q` | Opens the event in the browser, reads again, quits                                         |

The events are read again when the realtime socket says a calendar changed, every minute without it.

## Dependencies

[`app`](../app/README.md), [`i18n`](../i18n/README.md), [`live`](../live/README.md), [`refs`](../refs/README.md), [`session`](../session/README.md), [`tui`](../tui/README.md), [`when`](../when/README.md), the server's `pkg/api` and `pkg/realtime`, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Lip Gloss](https://github.com/charmbracelet/lipgloss).
