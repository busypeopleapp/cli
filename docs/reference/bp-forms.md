# bp forms (fm)

Show, submit and cancel the forms that the buttons of bots open

```sh
bp forms [command [command options]]
```

bp messages act opens a form, with the button of a message, and asks its questions on a terminal. These commands ask no answer: they are for scripts. A form is named by its id, which bp messages act gives in the plain and JSON modes. Only the person who opened it reads it, and it is deleted an hour after its last change.

## bp forms show

Show where a form is, and what it asks

```sh
bp forms show <form>
```

The state is open (to fill in), waiting (for the bot), done, canceled, or failed (the bot gave no form). --json gives the form with its inputs, rules and buttons, the values last sent and what the bot says is wrong with them.

## bp forms submit

Send the values of a form with one of its buttons

```sh
bp forms submit [options] <form> <button>
```

The button is named by its id. The values are a JSON object, by the id of the input: a text, a number, true or false, the id of an option, or a list of ids; a date is 2027-01-04, a time 09:30, a moment 2027-01-04T09:30:00+01:00. What is left out is empty, even an input the form starts with a value. bp checks them first: when some are wrong, nothing is sent, and --json gives the rules broken by each input. It then waits for the bot, for as long as --wait, and shows the form as it is: still waiting without an answer, which bp forms show reads later. bp never sends a form again by itself.

A button that asks to confirm needs --yes. One for people only is refused but on a terminal, where bp asks, whatever --yes says: it keeps an AI app from pressing it by mistake, not one that calls the API itself.

**Flags**

| Flag | Does |
|---|---|
| `--values-file, -F <file>` | reads the values, a JSON object, from this file; - reads stdin |
| `--submission <number>` | sends only if the form is still at this submission number, as bp forms show gave it |
| `--wait <duration>` | waits for the bot to answer a form, for at most this duration; 0 doesn't wait (default: 1m10s) |

## bp forms cancel

Cancel a form without sending it

```sh
bp forms cancel <form>
```

[All the commands and the global flags](README.md)
