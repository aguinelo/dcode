package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/aguinelo/dcode/internal/protocol"
)

// Note records something the person wrote down, with or without a turn running.
func (s *Session) Note(text string) error {
	_, err := s.log.Append(context.Background(), protocol.EventSessionNote, protocol.Note{Text: text})
	return err
}

// Judge records how the conversation went. The last verdict counts.
func (s *Session) Judge(v protocol.Verdict) error {
	_, err := s.log.Append(context.Background(), protocol.EventSessionVerdict, protocol.VerdictGiven{Verdict: v})
	return err
}

// Read returns the events of one recorded session, as ReadAll does.
func Read(dir, id string) ([]protocol.Event, error) {
	log, err := readLog(dir, id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return log.Replay(1), nil
}

// ReadAll returns the events of every session recorded in dir, without
// changing anything, whether or not a daemon has them open. The records that
// cannot be read are left out and told in damaged.
func ReadAll(dir string) (logs [][]protocol.Event, damaged, err error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil // no daemon ever ran
	}
	if err != nil {
		return nil, nil, fmt.Errorf("list sessions: %w", err)
	}
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".jsonl")
		if !ok {
			continue
		}
		log, err := readLog(dir, id)
		if err != nil {
			damaged = errors.Join(damaged, err)
			continue
		}
		logs = append(logs, log.Replay(1))
	}
	return logs, damaged, nil
}
