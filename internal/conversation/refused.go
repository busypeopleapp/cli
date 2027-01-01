package conversation

import (
	"errors"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/exitcode"
)

// RefusedError is why the server refuses a button, or the form it opened,
// when it says so by the type of its error.
type RefusedError struct {
	// Over is that it no longer works at all; else its bot doesn't answer
	// for now, and the same may work later, or was removed from the channel.
	Over bool
	// Text says it to the user.
	Text string
}

// Error implements error.
func (e *RefusedError) Error() string { return e.Text }

// Refused is err, an error of the API about a button or its form, as the user
// reads it: with a *RefusedError for the types that say why. The others,
// such as the Conflict of older servers, keep the message of the server.
func (c Client) Refused(err error) error {
	loc := c.St.Locale
	answer, ok := errors.AsType[*api.APIError](err)
	if !ok {
		return c.St.APIError(c.WS, err)
	}
	refused := &RefusedError{Over: true}
	switch api.ResterrorsErrorType(answer.Type) { //nolint:exhaustive // The others say no more.
	case api.ButtonOver:
		refused.Text = loc.Get("the button can no longer be used: it expired, was used, or is gone")
	case api.FormOver:
		refused.Text = loc.Get("the form is over: it ended, or was sent too many times")
	case api.BotUnavailable:
		refused.Over = false
		refused.Text = loc.Get("the bot doesn't answer right now, or was removed from the channel")
	default:
		return c.St.APIError(c.WS, err)
	}
	return exitcode.New(exitcode.Conflict, refused)
}
