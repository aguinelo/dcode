package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// Run shows the screen until the person quits or ctx ends. It returns an error
// if the program ended for any other reason.
func Run(ctx context.Context, opts Options, programOptions ...tea.ProgramOption) error {
	following, stop := context.WithCancel(ctx)
	defer stop()

	profile := colorprofile.ASCII
	if opts.Look.Color {
		profile = colorprofile.ANSI
	}
	m := newModel(following, opts)
	_, err := tea.NewProgram(m, append([]tea.ProgramOption{
		tea.WithContext(ctx), tea.WithColorProfile(profile),
	}, programOptions...)...).Run()
	switch {
	case m.fatal != nil:
		return m.fatal
	case ctx.Err() != nil:
		return nil // told to stop
	}
	return err
}
