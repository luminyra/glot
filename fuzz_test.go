package glot

import (
	"strings"
	"testing"
)

func FuzzAcceptLanguage(f *testing.F) {
	for _, s := range []string{"", "zh-CN,zh;q=0.9,en;q=0.8", "*;q=0", "de, *, en;q=0", "-;q=,_", "zh-Hant-TW-x-a", "fr;q=1.0000"} {
		f.Add(s)
	}
	b := matching(f, "en", "en", "zh-CN", "zh-TW", "sr-Latn")
	f.Fuzz(func(t *testing.T, header string) {
		l := b.For(header)
		if l == nil {
			t.Fatal("no localizer")
		}
		var ranges [maxRanges]acceptRange
		n := parseAccept(header, &ranges)
		for i := 1; i < n; i++ {
			if ranges[i-1].q < ranges[i].q {
				t.Fatal("unsorted")
			}
		}
		if c, ok := Canonical(header); ok {
			if again, ok := Canonical(c); !ok || again != c {
				t.Fatalf("Canonical(%q) = %q, then %q", header, c, again)
			}
		}
	})
}

func FuzzMessage(f *testing.F) {
	for _, s := range []string{"a {b} c", "{{}}", "{", "}{", "{a}{a}", "{{{x}}}"} {
		f.Add(s, "1.5c3")
	}
	f.Fuzz(func(t *testing.T, text, count string) {
		tmpl, err := compile(text)
		countOperands(count)
		if err != nil {
			return
		}
		m := new(message)
		m.forms[catOther] = tmpl
		l := newLocale("en")
		out, _ := l.render(m, args{}, false)
		if len(tmpl.parts) == 0 && strings.Count(out, "{") > strings.Count(text, "{") {
			t.Fatal(out)
		}
	})
}
