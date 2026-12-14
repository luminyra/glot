package glot

import (
	"fmt"
	"slices"
	"strings"
)

// IssueKind says how a locale differs from the default.
type IssueKind string

const (
	// Missing is a key of the default locale that the locale cannot find
	// among the locales of its language and script.
	Missing IssueKind = "missing"
	// Extra is a key that the default locale does not have.
	Extra IssueKind = "extra"
	// Placeholders is a message whose parameters differ from the default's.
	Placeholders IssueKind = "placeholders"
	// PluralForm is a plural message without a form that the language uses
	// for some whole number up to 200.
	PluralForm IssueKind = "plural"
)

// Issue is one finding of [Bundle.Check].
type Issue struct {
	Locale string
	Key    string
	Kind   IssueKind
	Detail string
}

// String describes the issue, as in "zh-CN: greeting: missing".
func (i Issue) String() string {
	s := i.Locale + ": " + i.Key + ": " + string(i.Kind)
	if i.Detail != "" {
		s += " (" + i.Detail + ")"
	}
	return s
}

// CheckError lists the issues that [Bundle.Check] found, sorted by locale and
// key.
type CheckError struct{ Issues []Issue }

// Error joins the issues, one per line.
func (e *CheckError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "glot: %d translation issues", len(e.Issues))
	for _, i := range e.Issues {
		b.WriteString("\n")
		b.WriteString(i.String())
	}
	return b.String()
}

// Check compares every locale with the default one and returns a
// [*CheckError] for missing and extra keys, different parameters and missing
// plural forms, or nil. Call it in a test so that CI finds them.
func (b *Bundle) Check() error {
	var issues []Issue
	// The default's keys are those of its own language and script.
	base := b.fallback.chain[0]
	reference := make(map[string]*message)
	for _, l := range b.fallback.chain {
		if l.lang != base.lang || l.script != base.script {
			continue
		}
		for key, m := range l.messages {
			if reference[key] == nil {
				reference[key] = m
			}
		}
	}
	for _, localizer := range b.localizers {
		own := localizer.chain[0]
		add := func(key string, kind IssueKind, detail string) {
			issues = append(issues, Issue{Locale: own.tag, Key: key, Kind: kind, Detail: detail})
		}
		for key, want := range reference {
			var found *message
			for _, l := range localizer.chain {
				if l.lang == own.lang && l.script == own.script && l.messages[key] != nil {
					found = l.messages[key]
					break
				}
			}
			if found == nil {
				add(key, Missing, "")
				continue
			}
			plural := want.plural || found.plural
			if a, z := want.params(plural), found.params(plural); !slices.Equal(a, z) {
				add(key, Placeholders, fmt.Sprintf("default has %v, locale has %v", a, z))
			}
		}
		for key, m := range own.messages {
			if reference[key] == nil {
				add(key, Extra, "")
			}
			if !m.plural {
				continue
			}
			var reported [numCategories]bool
			for n := range uint64(201) {
				if c := own.rules.category(intOperands(n)); m.forms[c] == nil && !reported[c] {
					reported[c] = true
					add(key, PluralForm, fmt.Sprintf("no %q form, used for %d", categoryNames[c], n))
				}
			}
		}
	}
	if len(issues) == 0 {
		return nil
	}
	slices.SortFunc(issues, func(a, z Issue) int { return strings.Compare(a.String(), z.String()) })
	return &CheckError{Issues: issues}
}

// params returns the sorted parameter names of every form. In a plural
// message count is implied, so a form need not write it.
func (m *message) params(plural bool) []string {
	var names []string
	for _, t := range m.forms {
		if t == nil {
			continue
		}
		for _, p := range t.parts {
			if !plural || p.param != countParam {
				names = append(names, p.param)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}
