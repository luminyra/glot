package glot

import (
	"log/slog"
	"strings"
	"sync"
	"unicode/utf8"
)

// Missing describes a message that could not be served as asked.
type Missing struct {
	// Locale is the locale that was asked for.
	Locale string
	// Key is the message key, cut to at most 256 bytes at a character
	// boundary.
	Key string
	// Param is the parameter the message needs and was not given, or "" when
	// the message itself is missing.
	Param string
	// Fallback is the locale of another language or script that served the
	// message instead, or "" when nothing did.
	Fallback string
}

// String describes the problem, as in "zh-CN: greeting: parameter name is
// missing".
func (m Missing) String() string {
	switch {
	case m.Param != "":
		return m.Locale + ": " + m.Key + ": parameter " + m.Param + " is missing"
	case m.Fallback != "":
		return m.Locale + ": " + m.Key + ": missing, served from " + m.Fallback
	}
	return m.Locale + ": " + m.Key + ": missing"
}

const (
	maxReports = 256
	maxKey     = 256
)

// reporter passes each distinct Missing on once.
type reporter struct {
	report func(Missing)
	mu     sync.Mutex
	seen   map[Missing]bool
}

// optional reports whether a key is looked up only to see whether an
// application defines it.
func optional(key string) bool {
	return strings.HasPrefix(key, "field/") || strings.HasPrefix(key, "veto/format/")
}

func (r *reporter) add(m Missing) {
	if optional(m.Key) {
		return
	}
	if len(m.Key) > maxKey {
		n := maxKey
		for n > 0 && !utf8.RuneStart(m.Key[n]) {
			n--
		}
		m.Key = m.Key[:n]
	}
	r.mu.Lock()
	if len(r.seen) >= maxReports || r.seen[m] {
		r.mu.Unlock()
		return
	}
	if r.seen == nil {
		r.seen = make(map[Missing]bool)
	}
	m.Key = strings.Clone(m.Key) // do not keep a request's buffer alive
	r.seen[m] = true
	r.mu.Unlock()
	if r.report != nil {
		r.report(m)
		return
	}
	slog.Default().Warn("glot: missing translation", "locale", m.Locale, "key", m.Key,
		"param", m.Param, "fallback", m.Fallback)
}
