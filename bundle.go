package glot

import (
	"cmp"
	"context"
	"fmt"
	"slices"
)

// Bundle holds the messages of every loaded locale. It does not change after
// [Load], so it is safe for concurrent use.
type Bundle struct {
	exact      map[string]*Localizer // by tag
	scripts    map[string]*Localizer // by language and script
	localizers []*Localizer          // sorted by tag
	fallback   *Localizer
}

// Localizer translates into one language, falling back to others for keys
// that it lacks. The methods of a nil *Localizer find no messages. A
// Localizer is safe for concurrent use.
type Localizer struct {
	tag, script string
	chain       []*locale
	missing     *reporter
}

// preferred is the region that stands for a language and script when a
// request names a region that is not loaded.
var preferred = map[string]string{"zh-Hans": "CN", "zh-Hant": "TW", "en": "US", "pt": "BR"}

func scriptKey(lang, script string) string { return lang + "-" + script }

func newBundle(fallback string, locales map[string]*locale, missing *reporter) (*Bundle, error) {
	groups := make(map[string][]*locale)
	names := make([]string, 0, len(locales))
	for name, l := range locales {
		names = append(names, name)
		key := scriptKey(l.lang, l.script)
		groups[key] = append(groups[key], l)
	}
	slices.Sort(names)
	for key, group := range groups {
		// A locale without a region comes first, then the preferred region.
		rank := func(l *locale) int {
			switch l.region {
			case "":
				return 0
			case preferred[key]:
				return 1
			}
			return 2
		}
		slices.SortFunc(group, func(a, b *locale) int {
			return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.tag, b.tag))
		})
	}
	base := locales[fallback]
	if base == nil {
		var t tag
		t.parse(fallback)
		if group := groups[scriptKey(string(t.buf[:t.lang]), t.effectiveScript())]; len(group) > 0 {
			base = group[0]
		}
	}
	if base == nil {
		return nil, fmt.Errorf("glot: no messages for the default locale %q", fallback)
	}
	b := &Bundle{exact: make(map[string]*Localizer), scripts: make(map[string]*Localizer)}
	// chain lists l, the locales that share its language and script, then
	// the same for the default.
	chain := func(l *locale) []*locale {
		out := []*locale{l}
		for _, first := range []*locale{l, base} {
			for _, other := range append([]*locale{first}, groups[scriptKey(first.lang, first.script)]...) {
				if !slices.Contains(out, other) {
					out = append(out, other)
				}
			}
		}
		return out
	}
	for _, name := range names {
		l := locales[name]
		localizer := &Localizer{tag: name, script: l.script, chain: chain(l), missing: missing}
		b.exact[name] = localizer
		b.localizers = append(b.localizers, localizer)
	}
	for key, group := range groups {
		b.scripts[key] = b.exact[group[0].tag]
	}
	b.fallback = b.exact[base.tag]
	return b, nil
}

// For returns the localizer for the given preferences, each a language tag
// or an Accept-Language value, such as a user's saved language followed by
// the request header. The first preference that names a language the bundle
// can serve wins; without one, For returns the default locale's localizer. It
// never serves a language in another script than the one asked for, so zh-TW
// does not get Simplified Chinese unless that is the default. For does not
// allocate.
func (b *Bundle) For(acceptLanguage ...string) *Localizer {
	for _, header := range acceptLanguage {
		if header == "" {
			continue
		}
		if l := b.match(header); l != nil {
			return l
		}
	}
	return b.fallback
}

// Languages returns the tags of the loaded locales, sorted.
func (b *Bundle) Languages() []string {
	out := make([]string, len(b.localizers))
	for i, l := range b.localizers {
		out[i] = l.tag
	}
	return out
}

// Translate renders the message for key in the language that acceptLanguage
// asks for. It reports false when no locale in the fallback chain has the
// key, or the message uses a parameter that params does not provide. It is
// the Translator interface of github.com/luminyra/trans.
func (b *Bundle) Translate(acceptLanguage, key string, params map[string]any) (string, bool) {
	return b.For(acceptLanguage).Lookup(key, params)
}

// Language returns the tag of the localizer's locale, such as "zh-CN", or ""
// for a nil localizer. A key that the locale lacks may come from another.
func (l *Localizer) Language() string {
	if l == nil {
		return ""
	}
	return l.tag
}

func (l *Localizer) find(key string) (*locale, *message) {
	if l == nil {
		return nil, nil
	}
	for _, from := range l.chain {
		if m := from.messages[key]; m != nil {
			return from, m
		}
	}
	return nil, nil
}

// T returns the message for key with the parameters given as name and value
// pairs, as in T("greeting", "name", user). It returns key when there is no
// message, and leaves "{name}" for a parameter that is not given. The count
// parameter selects the form of a plural message. Values are not escaped.
// Problems are reported to Options.OnMissing.
func (l *Localizer) T(key string, kv ...any) string {
	from, m := l.find(key)
	if m == nil {
		l.report(key, "", nil)
		return key
	}
	s, missing := from.render(m, args{pairs: kv}, false)
	l.report(key, missing, from)
	return s
}

// Lookup returns the message for key with params. It reports false when
// there is no message, or the message needs a parameter that params does not
// hold, such as count for a plural message. Both are reported to
// Options.OnMissing.
func (l *Localizer) Lookup(key string, params map[string]any) (string, bool) {
	from, m := l.find(key)
	if m == nil {
		l.report(key, "", nil)
		return "", false
	}
	s, missing := from.render(m, args{params: params}, true)
	l.report(key, missing, from)
	return s, missing == ""
}

// report records that key was missing, lacked the parameter param, or was
// served by from in another language.
func (l *Localizer) report(key, param string, from *locale) {
	if l == nil {
		return
	}
	switch {
	case param != "":
		l.missing.add(Missing{Locale: l.tag, Key: key, Param: param})
	case from == nil:
		l.missing.add(Missing{Locale: l.tag, Key: key})
	case from != l.chain[0] && (from.lang != l.chain[0].lang || from.script != l.script):
		l.missing.add(Missing{Locale: l.tag, Key: key, Fallback: from.tag})
	}
}

type contextKey struct{}

// NewContext returns a context that carries l.
func NewContext(ctx context.Context, l *Localizer) context.Context {
	return context.WithValue(ctx, contextKey{}, l)
}

// FromContext returns the localizer in ctx, or nil, whose T returns keys.
func FromContext(ctx context.Context) *Localizer {
	l, _ := ctx.Value(contextKey{}).(*Localizer)
	return l
}
