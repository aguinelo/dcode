package session

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"time"
)

// ErrInvalidID reports a session id that cannot be used as a file name.
var ErrInvalidID = errors.New("invalid session id")

const (
	crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	maxIDLen  = 128
)

// NewID returns a ULID: unique, and sortable by the millisecond it was made.
func NewID() string {
	var random [10]byte
	rand.Read(random[:]) // never returns an error
	return ulid(time.Now(), random)
}

// ulid encodes 48 bits of time and 80 random bits as 26 base-32 characters.
func ulid(at time.Time, random [10]byte) string {
	hi := uint64(at.UnixMilli())<<16 | uint64(binary.BigEndian.Uint16(random[:2]))
	lo := binary.BigEndian.Uint64(random[2:])

	var out [26]byte
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return string(out[:])
}

// ValidID reports whether id is safe as a file name. It allows a closed
// alphabet instead of listing what is dangerous.
func ValidID(id string) bool {
	if id == "" || len(id) > maxIDLen {
		return false
	}
	for _, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
