package i18n_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/i18n"
)

func TestResolve(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		lang string
		env  map[string]string
		want string
	}{
		{name: "nothing", want: "en_US"},
		{name: "flag first", lang: "fr", env: map[string]string{"LC_ALL": "en_US.UTF-8"}, want: "fr_FR"},
		{name: "LC_ALL before LANG", env: map[string]string{"LC_ALL": "fr_FR.UTF-8", "LANG": "en_US"}, want: "fr_FR"},
		{
			name: "LC_MESSAGES before LANG",
			env:  map[string]string{"LC_MESSAGES": "fr_CA", "LANG": "en_US"},
			want: "fr_FR",
		},
		{name: "LANG", env: map[string]string{"LANG": "fr_FR.UTF-8@euro"}, want: "fr_FR"},
		{name: "dash", lang: "fr-FR", want: "fr_FR"},
		{name: "C", env: map[string]string{"LANG": "C.UTF-8"}, want: "en_US"},
		{name: "unsupported", lang: "de_DE", want: "en_US"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := i18n.Resolve(tt.lang, func(name string) string { return tt.env[name] })
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPOFileForDomain(t *testing.T) {
	t.Parallel()
	got, err := i18n.POFileForDomain("Test domain")
	require.NoError(t, err)
	assert.Equal(t, "test_domain.po", got)
	_, err = i18n.POFileForDomain(" ")
	require.Error(t, err)
}

func TestLoad(t *testing.T) {
	t.Parallel()
	data := fstest.MapFS{
		"fr_FR/default.po": &fstest.MapFile{Data: []byte(`msgid ""
msgstr ""
"Content-Type: text/plain; charset=UTF-8\n"
"Plural-Forms: nplurals=2; plural=(n > 1);\n"

msgid "Hello %s"
msgstr "Bonjour %s"

msgid "one task"
msgid_plural "%d tasks"
msgstr[0] "%d tâche"
msgstr[1] "%d tâches"
`)},
	}

	fr, err := i18n.Load(data, "fr_FR")
	require.NoError(t, err)
	assert.Equal(t, "fr_FR", fr.Code())
	assert.Equal(t, "Bonjour Ana", fr.Get("Hello %s", "Ana"))
	assert.Equal(t, "3 tâches", fr.GetN("one task", "%d tasks", 3, 3))
	assert.Equal(t, "Untranslated", fr.Get("Untranslated"))
	require.EqualError(t, fr.Errorf("Hello %s", "Ana"), "Bonjour Ana")

	en, err := i18n.Load(data, "en_US")
	require.NoError(t, err)
	assert.Equal(t, "Hello Ana", en.Get("Hello %s", "Ana"))
	assert.Equal(t, "one task", en.GetN("one task", "%d tasks", 1))
	assert.Equal(t, "2 tasks", en.GetCN("ctx", "one task", "%d tasks", 2, 2))
}
