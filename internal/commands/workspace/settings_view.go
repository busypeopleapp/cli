package workspace

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/tui"
)

type setting = api.WorkspacesWorkspaceSettingOutput

// settingsView opens the interactive list of settings, read again with
// list: Enter changes one, d gives it back its default.
func (o *opened) settingsView(
	ctx context.Context, env tui.Env, settings []setting, list func(ctx context.Context) ([]setting, error),
) error {
	loc := o.st.Locale
	return tui.Records[setting]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Settings"), Columns: settingColumns(o.st), Row: settingRow, List: list,
		Actions: []tui.RecordAction[setting]{
			{Key: "enter", Help: loc.Get("change"), Run: o.editSetting},
			{
				Key: "d", Help: loc.Get("default value"),
				Run: func(ctx context.Context, env tui.Env, s setting) (string, error) {
					return o.changeSetting(ctx, env, s, nil)
				},
				Enabled: func(s setting) bool { return s.Customized },
			},
		},
	}.Show(ctx, env, settings)
}

// editSetting asks for the value of a setting, starting from the one it
// has, and gives it.
func (o *opened) editSetting(ctx context.Context, env tui.Env, s setting) (string, error) {
	st := o.st
	answer := shown(s, s.Value)
	options := settingOptions(s)
	about := []string{deref(s.Description)}
	if len(options) == 0 {
		about = append(about, takes(st, s))
	}
	if err := tui.Form(ctx, env, []tui.FormField{{
		Title:       s.Title,
		Description: strings.TrimSpace(strings.Join(about, "\n")),
		Value:       &answer,
		Options:     options,
		Check: func(text string) error {
			_, err := settingValue(st, s, strings.TrimSpace(text))
			return err
		},
	}}); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	value, err := settingValue(st, s, strings.TrimSpace(answer))
	if err != nil {
		return "", err
	}
	if *value == s.Value {
		return "", tui.ErrAborted
	}
	return o.changeSetting(ctx, env, s, value)
}

// changeSetting gives a setting a value, nil for its default, once what
// it changes for people is confirmed.
func (o *opened) changeSetting(ctx context.Context, env tui.Env, s setting, value *string) (string, error) {
	to := s.Default
	if value != nil {
		to = *value
	}
	question, err := o.settingQuestion(ctx, s, &to)
	if err != nil {
		return "", err
	}
	if question != "" {
		if err = o.st.ConfirmIn(ctx, env, question); err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
	}
	if _, err = o.setSettings(ctx, map[string]*string{s.Key: value}, false); err != nil {
		return "", err
	}
	s.Value = to
	return nowIs(o.st, s), nil
}

func settingColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("KEY"), loc.Get("VALUE"), loc.Get("DEFAULT"), loc.Get("WHAT")}
}

func settingRow(s api.WorkspacesWorkspaceSettingOutput) []string {
	return []string{s.Key, shown(s, s.Value), shown(s, s.Default), s.Title}
}
