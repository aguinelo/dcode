package main

import (
	"fmt"
	"strings"

	"github.com/aguinelo/dcode/internal/config"
	"github.com/aguinelo/dcode/internal/tui"
)

// language returns the language of the interface: $DCODE_LANG, then the
// person's file, then what the machine says.
func language(getenv func(string) string) (string, error) {
	settings, err := config.Load(getenv)
	if err != nil {
		return "", err
	}
	chosen, _ := settings.Get(config.UILang)
	if chosen.Source != config.SourceUser {
		return tui.Language(getenv), nil
	}
	lang, ok := tui.ParseLanguage(chosen.Value)
	if !ok {
		return "", fmt.Errorf("read %s: there is no language %q for %s; there are %s", chosen.Origin, chosen.Value, config.UILang, strings.Join(tui.Languages(), " and "))
	}
	return lang, nil
}
