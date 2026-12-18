package glot

import (
	"bytes"
	"io/fs"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMissing(t *testing.T) {
	source := files(
		"en.json", `{"greet":"Hello, {name}","only":"english","n":{"one":"one","other":"{count}"}}`,
		"en-GB.json", `{}`,
		"zh-CN.json", `{"greet":"你好，{name}","n":{"other":"{count}"}}`,
	)
	var got []string
	r, err := NewReloader(Options{NoBuiltin: true, OnMissing: func(m Missing) { got = append(got, m.String()) }}, source)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		r.Translate("zh", "greet", nil)
		r.Translate("zh", "only", nil)
		r.Translate("zh", "absent", nil)
		r.For("zh").T("greet")
		r.For("zh").T("n")
		r.For("en-GB").T("only") // the same language
		r.For("en").T("greet", "name", "x")
		r.Translate("zh", "field/email", nil)
		r.Translate("zh", "veto/format/separator", nil)
		if err := r.Reload(); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"zh-CN: greet: parameter name is missing",
		"zh-CN: only: missing, served from en",
		"zh-CN: absent: missing",
		"zh-CN: n: parameter count is missing",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	// Bounded in number and in size.
	for i := range 1000 {
		r.For("zh").T(strconv.Itoa(i) + strings.Repeat("k", 1000))
	}
	if n := len(r.missing.seen); n != maxReports {
		t.Error("kept", n)
	}
	for m := range r.missing.seen {
		if len(m.Key) > maxKey {
			t.Error("long key")
		}
	}
}

func TestMissingIsLogged(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(old)
	b := load(t, Options{}, files("en.json", `{}`))
	b.For("").T("absent")
	b.For("").T("absent")
	if n := strings.Count(out.String(), "key=absent"); n != 1 {
		t.Error(out.String())
	}
}

func TestDefaultBuiltin(t *testing.T) {
	own := files("en.json", `{"veto/REQUIRED":"own"}`)
	for _, tc := range []struct {
		sources []fs.FS
		want    string
	}{
		{nil, "is required"},
		{[]fs.FS{own}, "own"},
		{[]fs.FS{Builtin(), own}, "own"},
		{[]fs.FS{own, Builtin()}, "own"},
	} {
		b, err := Load(Options{}, tc.sources...)
		if err != nil {
			t.Fatal(err)
		}
		if got := b.For("en").T("veto/REQUIRED"); got != tc.want || b.For("zh").Language() != "zh-CN" {
			t.Error(tc.sources, got)
		}
	}
	if _, err := Load(Options{NoBuiltin: true}); err == nil {
		t.Error("loaded nothing")
	}
	b, err := Load(Options{NoBuiltin: true}, Builtin())
	if err != nil || b.For("zh").T("veto/REQUIRED") != "为必填项" {
		t.Error(err)
	}
}

func TestRequire(t *testing.T) {
	b := load(t, Options{}, files(
		"en.json", `{"a":"a {id}","b":"b","n":{"other":"{count} of {what}"},"only":"x"}`,
		"en-GB.json", `{}`,
		"zh-CN.json", `{"a":"甲 {id} {extra}","b":"乙","n":{"other":"{what}"}}`,
	))
	if err := b.Require(map[string]map[string]any{"b": {}, "a": nil}); err != nil {
		t.Error(err)
	}
	err := b.Require(map[string]map[string]any{
		"a": {"id": 1}, "n": {"what": ""}, "only": nil,
	})
	want := []string{
		"en: n: placeholders ({count} is not passed)",
		"en-GB: n: placeholders ({count} is not passed)",
		"zh-CN: a: placeholders ({extra} is not passed)",
		"zh-CN: n: placeholders ({count} is not passed)",
		"zh-CN: only: missing",
	}
	var got []string
	if check, ok := err.(*CheckError); ok {
		for _, issue := range check.Issues {
			got = append(got, issue.String())
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestMissingKeyCutAtRuneBoundary(t *testing.T) {
	var got Missing
	r := reporter{report: func(m Missing) { got = m }}
	r.add(Missing{Locale: "zh-CN", Key: "kk" + strings.Repeat("语", 100)}) // byte 256 is inside a rune
	if len(got.Key) != 254 || !utf8.ValidString(got.Key) {
		t.Errorf("key cut to %d bytes, valid %t", len(got.Key), utf8.ValidString(got.Key))
	}
}
