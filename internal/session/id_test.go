package session

import (
	"testing"
	"time"
)

func TestULID_KnownVector(t *testing.T) {
	// The timestamp is the example in the ULID specification.
	at := time.UnixMilli(1469918176385)

	if got, want := ulid(at, [10]byte{}), "01ARYZ6S410000000000000000"; got != want {
		t.Errorf("ulid = %s, want %s", got, want)
	}
	ones := [10]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	if got, want := ulid(at, ones), "01ARYZ6S41ZZZZZZZZZZZZZZZZ"; got != want {
		t.Errorf("ulid = %s, want %s", got, want)
	}
}

func TestULID_SortsByTime(t *testing.T) {
	ones := [10]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	base := time.UnixMilli(1_797_858_000_000)

	previous := ulid(base, ones)
	for _, step := range []time.Duration{time.Millisecond, time.Second, 24 * time.Hour, 10 * 365 * 24 * time.Hour} {
		next := ulid(base.Add(step), [10]byte{})
		if next <= previous {
			t.Errorf("%s, taken %v later, does not sort after %s", next, step, previous)
		}
	}
}

func TestNewID_IsValidAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := NewID()
		if len(id) != 26 || !ValidID(id) {
			t.Fatalf("NewID returned %q", id)
		}
		if seen[id] {
			t.Fatalf("NewID repeated %q", id)
		}
		seen[id] = true
	}
}
