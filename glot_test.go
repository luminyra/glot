package glot

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"
)

func files(pairs ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i]] = &fstest.MapFile{Data: []byte(pairs[i+1])}
	}
	return m
}

func load(t testing.TB, opts Options, sources ...fs.FS) *Bundle {
	t.Helper()
	b, err := Load(opts, sources...)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func matching(t testing.TB, def string, tags ...string) *Bundle {
	m := fstest.MapFS{}
	for _, tag := range tags {
		m[tag+".json"] = &fstest.MapFile{Data: []byte(`{"name":"` + tag + `"}`)}
	}
	return load(t, Options{Default: def}, m)
}

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"zh_cn": "zh-CN", "ZH-hant-tw": "zh-Hant-TW", "en": "en", "es-419": "es-419",
		"ca-ES-valencia": "ca-ES-valencia", "de-CH-1901": "de-CH-1901", "en-US-u-ca-buddhist": "en-US",
		"en-x-private": "en", "iw": "he", "in-ID": "id-ID", "ji": "yi", "yue": "yue",
		"": "", "e": "", "12": "", "en-": "", "en--US": "", "en-US!": "", "en-toolongsubtag": "",
		"abcdefghi": "", "en-USA": "", "en-US-Latn": "", "zh.CN": "", "*": "",
		strings.Repeat("a", 100): "", "en-" + strings.Repeat("abcdefgh-", 7) + "abcdefg": "",
	} {
		got, ok := Canonical(in)
		if got != want || ok != (want != "") {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestMatching(t *testing.T) {
	all := matching(t, "en", "en", "en-GB", "zh-CN", "zh-TW", "zh-HK", "pt-BR", "pt-PT", "sr", "sr-Latn", "fr", "ha-Latn", "ms")
	simplified := matching(t, "en", "en", "zh-CN")
	traditional := matching(t, "en", "en", "zh-TW")
	chineseDefault := matching(t, "zh-Hans", "en", "zh-CN")
	for _, tc := range []struct {
		b      *Bundle
		header string
		want   string
	}{
		{all, "", "en"},
		{all, "en-GB", "en-GB"},
		{all, "en-AU", "en"},
		{all, "zh", "zh-CN"},
		{all, "zh-SG", "zh-CN"},
		{all, "zh-Hans-HK", "zh-CN"},
		{all, "zh-Hans-CN", "zh-CN"},
		{all, "zh-Hant", "zh-TW"},
		{all, "zh-Hant-HK", "zh-HK"},
		{all, "zh-MO", "zh-TW"},
		{all, "zh-hk", "zh-HK"},
		{all, "pt", "pt-BR"},
		{all, "pt-AO", "pt-BR"},
		{all, "pt-PT", "pt-PT"},
		{all, "sr-RS", "sr"},
		{all, "sr-ME", "sr-Latn"},
		{all, "sr-Cyrl-ME", "sr"},
		{all, "ha-Latn-NG", "ha-Latn"},
		{all, "fr-Latn", "fr"},
		{all, "ms-Arab", "en"},
		{all, "ms-Latn-SG", "ms"},
		{all, "de, fr;q=0.5", "fr"},
		{all, "fr;q=0.5, zh;q=0.9", "zh-CN"},
		{all, "fr;q=0.8, pt;q=0.8", "fr"},
		{all, "fr;q=0, pt;q=0.1", "pt-BR"},
		{all, "de, *;q=0.5", "en"},
		{all, "de, *, en;q=0", "fr"},
		{all, "fr, fr;q=0", "en"},
		{all, "zh, zh-CN;q=0", "en"},
		{all, "x, ;, fr;q=2, fr;q=x, fr;q=0.5555, fr;q=1.5, fr;q=, pt;a=b; Q = 0.3", "pt-BR"},
		{all, "fr;q=1.000", "fr"},
		{all, "fr;q=0.x", "en"},
		{all, "fr;q=01", "en"},
		{simplified, "zh-TW", "en"},
		{simplified, "zh-HK, en;q=0.5", "en"},
		{simplified, "zh-Hant-CN", "en"},
		{traditional, "zh-CN", "en"},
		{traditional, "zh", "en"},
		{traditional, "zh-HK", "zh-TW"},
		{chineseDefault, "", "zh-CN"},
		{chineseDefault, "de", "zh-CN"},
	} {
		if got := tc.b.For(tc.header).Language(); got != tc.want {
			t.Errorf("For(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
	if got := all.For("", "de", "fr", "pt").Language(); got != "fr" {
		t.Error("preference order", got)
	}
	if got := all.For().Language(); got != "en" {
		t.Error("no preference", got)
	}
	onlyRefused := matching(t, "en", "en")
	if got := onlyRefused.For("*, en;q=0").Language(); got != "en" {
		t.Error("everything refused", got)
	}
	if !slices.Contains(all.Languages(), "zh-TW") || !slices.IsSorted(all.Languages()) {
		t.Error("languages", all.Languages())
	}
}

func TestBounds(t *testing.T) {
	b := matching(t, "en", "en", "fr")
	long := strings.Repeat("xx,", 1000) + "fr"
	if got := b.For(long).Language(); got != "en" {
		t.Error("read past the length limit", got)
	}
	if got := b.For(strings.Repeat("xx,", 40) + "fr").Language(); got != "en" {
		t.Error("read past the range limit", got)
	}
	if got := b.For("fr," + strings.Repeat("x", 3000)).Language(); got != "fr" {
		t.Error("lost the first range", got)
	}
	if got := b.For(strings.Repeat("f", 3000)).Language(); got != "en" {
		t.Error("one long range", got)
	}
	// A cut must not turn "fr-..." into "fr".
	if got := b.For(strings.Repeat(" ", maxHeader-2) + "fr-CA-toolongsubtag").Language(); got != "en" {
		t.Error("used a cut range", got)
	}
}

func TestMessages(t *testing.T) {
	b := load(t, Options{}, files(
		"en.json", `{"hello":"Hello, {name}!","braces":"{{x}} {a.b_1}","plain":"ok",
			"mail":{"subject":"Order {id}","body":{"files":{"one":"one file","other":"{count} files"}}},
			"notplural":{"one":"1","two":"2"},
			"nested":{"other":{"deep":"x"},"one":"y"},
			"list":"{v}","only.en":"english"}`,
		"de.json", `{"hello":"Hallo, {name}!"}`,
		"zh-CN.json", `{"list":"{v}","mail":{"body":{"files":{"other":"{count} 个文件"}}}}`,
	))
	en := b.For("en")
	for _, tc := range []struct{ got, want string }{
		{en.T("hello", "name", "Ann"), "Hello, Ann!"},
		{en.T("hello"), "Hello, {name}!"},
		{en.T("hello", "name"), "Hello, {name}!"},
		{en.T("hello", 1, 2), "Hello, {name}!"},
		{en.T("hello", "name", nil), "Hello, {name}!"},
		{en.T("braces", "a.b_1", 7), "{x} 7"},
		{en.T("plain"), "ok"},
		{en.T("absent"), "absent"},
		{en.T("mail.subject", "id", "{name}"), "Order {name}"},
		{en.T("mail.body.files", "count", 1), "one file"},
		{en.T("mail.body.files", "count", 0), "0 files"},
		{en.T("mail.body.files", "count", "1.0"), "1.0 files"},
		{en.T("mail.body.files"), "{count} files"},
		{en.T("mail.body.files", "count", "many"), "many files"},
		{en.T("notplural.two"), "2"},
		{en.T("nested.other.deep"), "x"},
		{en.T("nested.one"), "y"},
		{b.For("de").T("hello", "name", "Ann"), "Hallo, Ann!"},
		{b.For("de").T("only.en"), "english"},
		{b.For("zh").T("only.en"), "english"},
		{b.For("zh").T("mail.body.files", "count", 1), "1 个文件"},
		{en.T("list", "v", []string{"a", "b"}), "a, b"},
		{b.For("zh").T("list", "v", []string{"a", "b"}), "a、b"},
		{en.T("list", "v", []any{1, "b"}), "1, b"},
		{en.T("list", "v", int64(-2)), "-2"},
		{en.T("list", "v", int32(3)), "3"},
		{en.T("list", "v", uint(4)), "4"},
		{en.T("list", "v", uint64(5)), "5"},
		{en.T("list", "v", uint32(6)), "6"},
		{en.T("list", "v", 1.5), "1.5"},
		{en.T("list", "v", float32(2.5)), "2.5"},
		{en.T("list", "v", 90*time.Second), "1m30s"},
		{en.T("list", "v", true), "true"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
	if s, ok := b.Translate("de", "hello", map[string]any{"name": "Bo"}); !ok || s != "Hallo, Bo!" {
		t.Error(s, ok)
	}
	for _, params := range []map[string]any{nil, {}, {"other": 1}, {"name": nil}} {
		if s, ok := b.Translate("de", "hello", params); ok || s != "" {
			t.Error("rendered without its parameter", s)
		}
	}
	if _, ok := b.Translate("en", "mail.body.files", nil); ok {
		t.Error("plural without count")
	}
	if _, ok := b.Translate("en", "absent", nil); ok {
		t.Error("absent key")
	}
	if s, ok := b.Translate("en", "plain", nil); !ok || s != "ok" {
		t.Error(s, ok)
	}
	var none *Localizer
	if none.T("k") != "k" || none.Language() != "" {
		t.Error("nil localizer")
	}
	if _, ok := none.Lookup("k", nil); ok {
		t.Error("nil localizer found a message")
	}
}

func TestOverride(t *testing.T) {
	b := load(t, Options{}, Builtin(), files(
		"en.json", `{"veto/REQUIRED":"cannot be blank"}`,
		"zh_cn.json", `{"veto/TOO_SHORT":"太短"}`,
	))
	if got := b.For("en").T("veto/REQUIRED"); got != "cannot be blank" {
		t.Error(got)
	}
	if got := b.For("zh").T("veto/TOO_SHORT"); got != "太短" {
		t.Error(got)
	}
	if got := b.For("zh").T("veto/REQUIRED"); got != "为必填项" {
		t.Error(got)
	}
}

// The reasons of veto's built-in rules and of the violations trans makes,
// and the codes of trans. glot imports neither.
func TestBuiltin(t *testing.T) {
	b := load(t, Options{}, Builtin())
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"count": 2, "min": "1", "max": "9", "values": []string{"a"}, "index": 0, "type": "number"}
	keys := strings.Fields(`veto/REQUIRED veto/ONE_OF veto/TOO_SMALL veto/TOO_LARGE veto/OUT_OF_RANGE
		veto/TOO_SHORT veto/TOO_LONG veto/TOO_FEW veto/TOO_MANY veto/INVALID_FORMAT veto/EMAIL veto/URL
		veto/UUID veto/PRINTABLE veto/DUPLICATE veto/INVALID_VALUE veto/INVALID_TYPE veto/OMITTED`)
	for code := range strings.FieldsSeq(`CANCELLED UNKNOWN INVALID_ARGUMENT DEADLINE_EXCEEDED NOT_FOUND
		ALREADY_EXISTS PERMISSION_DENIED RESOURCE_EXHAUSTED FAILED_PRECONDITION ABORTED OUT_OF_RANGE
		UNIMPLEMENTED INTERNAL UNAVAILABLE DATA_LOSS UNAUTHENTICATED HTTP_405 HTTP_413 HTTP_415`) {
		keys = append(keys, "trans/"+code)
	}
	for _, lang := range []string{"en", "zh-CN"} {
		for _, key := range keys {
			if _, ok := b.Translate(lang, key, params); !ok {
				t.Errorf("%s lacks %s", lang, key)
			}
		}
	}
}

func TestLoadErrors(t *testing.T) {
	for _, tc := range []struct {
		opts    Options
		sources []fs.FS
		want    string
	}{
		{Options{Default: "!"}, nil, "invalid default"},
		{Options{}, nil, "no locale files"},
		{Options{}, []fs.FS{nil}, "is nil"},
		{Options{}, []fs.FS{files()}, "no locale files"},
		{Options{}, []fs.FS{files("locales/en.json", `{}`)}, "only directories"},
		{Options{}, []fs.FS{os.DirFS("does-not-exist")}, "no such file"},
		{Options{}, []fs.FS{files("README.md", `x`)}, "not a language tag"},
		{Options{}, []fs.FS{files("en.toml", `x`)}, "Decode is nil"},
		{Options{}, []fs.FS{files("en.json", `{`)}, "en.json"},
		{Options{}, []fs.FS{files("en.json", `{"a":"b","a":"c"}`)}, "en.json"},
		{Options{}, []fs.FS{files("zh_CN.json", `{}`, "zh-CN.json", `{}`)}, "same locale"},
		{Options{}, []fs.FS{files("fr.json", `{}`)}, `default locale "en"`},
		{Options{}, []fs.FS{files("en.json", `{"a":1}`)}, "string or a table"},
		{Options{}, []fs.FS{files("en.json", `{"a":"{"}`)}, "unclosed"},
		{Options{}, []fs.FS{files("en.json", `{"a":"}"}`)}, "unmatched"},
		{Options{}, []fs.FS{files("en.json", `{"a":"{ x }"}`)}, "invalid parameter"},
		{Options{}, []fs.FS{files("en.json", `{"a":"{}"}`)}, "invalid parameter"},
		{Options{}, []fs.FS{files("en.json", `{"a":"{1}"}`)}, "invalid parameter"},
		{Options{}, []fs.FS{files("en.json", `{"a":{"other":"{"}}`)}, "a: unclosed"},
		{Options{}, []fs.FS{files("en.json", `{"":"x"}`)}, "empty key"},
		{Options{}, []fs.FS{files("en.json", `{"a":{"b":"x"},"a.b":"y"}`)}, "defined twice"},
		{Options{}, []fs.FS{files("en.json", `{"a.other":"y","a":{"other":"x"},"a.b":"","c":{"d":{"other":"{"}}}`)}, "unclosed"},
		{Options{}, []fs.FS{files("en.json", strings.Repeat(`{"a":`, 40)+`"x"`+strings.Repeat("}", 40))}, "too deeply"},
	} {
		if _, err := Load(tc.opts, tc.sources...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: got %v, want %q", tc.sources, err, tc.want)
		}
	}
}

func TestSources(t *testing.T) {
	// Directories and dot files are ignored next to locale files.
	b := load(t, Options{Default: "en-US", Decode: func(data []byte, v any) error {
		return json.Unmarshal(data, v)
	}}, files("en.conf", `{"k":"v"}`, ".hidden", "x", "sub/x.json", "x"))
	if got := b.For("").T("k"); got != "v" || b.For("").Language() != "en" {
		t.Error(got)
	}
}

func TestCheck(t *testing.T) {
	b := load(t, Options{}, files(
		"en.json", `{"a":"{x}","b":"b","c":{"one":"one","other":"{count}"},"d":"{count}"}`,
		"en-GB.json", `{"a":"{x}"}`,
		"ru.json", `{"a":"{y}","c":{"one":"{count}","other":"{count}"},"d":{"one":"x","other":"{count}","few":"","many":""},"z":"z"}`,
		"zh-CN.json", `{"a":"{x}","b":"b","c":{"other":"{count} 个"},"d":"{count}"}`,
	))
	err := b.Check()
	check, ok := errors.AsType[*CheckError](err)
	if !ok {
		t.Fatal(err)
	}
	var got []string
	for _, issue := range check.Issues {
		got = append(got, issue.Locale+" "+issue.Key+" "+string(issue.Kind))
	}
	want := []string{
		"ru a placeholders", "ru b missing", "ru c plural", "ru c plural", "ru z extra",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	for _, text := range []string{"5 translation issues", "ru: b: missing", "default has [x], locale has [y]"} {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("%q lacks %q", err, text)
		}
	}
}

func TestMiddleware(t *testing.T) {
	b := load(t, Options{}, Builtin())
	var got string
	h := b.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context()).Language()
	}))
	for _, tc := range []struct {
		headers []string
		vary    string
		want    string
		values  int
	}{
		{nil, "", "en", 1},
		{[]string{"zh"}, "", "zh-CN", 1},
		{[]string{"de", "zh"}, "", "zh-CN", 1},
		{[]string{"zh"}, "Origin, accept-language", "zh-CN", 1},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		for _, v := range tc.headers {
			r.Header.Add("Accept-Language", v)
		}
		w := httptest.NewRecorder()
		if tc.vary != "" {
			w.Header().Set("Vary", tc.vary)
		}
		h.ServeHTTP(w, r)
		if got != tc.want || len(w.Header()["Vary"]) != tc.values {
			t.Errorf("%v: %q, Vary %q", tc.headers, got, w.Header()["Vary"])
		}
	}
	if FromContext(context.Background()) != nil {
		t.Error("localizer from an empty context")
	}
}

func TestForAllocations(t *testing.T) {
	b := load(t, Options{}, Builtin())
	for _, header := range []string{"", "en", "zh-CN,zh;q=0.9,en;q=0.8", "de-DE, fr;q=0.5, *;q=0.1", "zh-Hans-HK", "zh, en;q=0"} {
		if allocs := testing.AllocsPerRun(100, func() { b.For(header) }); allocs != 0 {
			t.Errorf("For(%q): %v allocations", header, allocs)
		}
	}
}

func TestReloader(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "en.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := NewReloader(Options{}, os.DirFS(dir)); err == nil {
		t.Fatal("loaded nothing")
	}
	write(`{"k":"one"}`)
	r, err := NewReloader(Options{}, os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	get := func() string {
		s, _ := r.Translate("en", "k", nil)
		return s
	}
	write(`{"k":"two"}`)
	if get() != "one" || r.Reload() != nil || get() != "two" || r.For("en").T("k") != "two" {
		t.Fatal("reload", get())
	}
	write(`{`)
	if r.Reload() == nil || get() != "two" || r.Bundle() == nil {
		t.Fatal("kept a broken bundle")
	}
	var served string
	h := r.Middleware(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		served = FromContext(req.Context()).T("k")
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if served != "two" {
		t.Error(served)
	}
}

func TestRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source := files("en.json", `{"k":"one"}`)
		var reports atomic.Int32
		r, err := NewReloader(Options{OnError: func(error) { reports.Add(1) }}, source)
		if err != nil {
			t.Fatal(err)
		}
		kick := make(chan struct{})
		manual := func(ctx context.Context, notify func()) error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-kick:
					notify()
					notify()
				}
			}
		}
		broken := func(context.Context, func()) error { return errors.New("watch failed") }
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error)
		go func() { done <- r.Run(ctx, manual, broken) }()
		synctest.Wait()
		if reports.Load() != 1 {
			t.Fatal("trigger error not reported")
		}
		if err := r.Run(ctx); err == nil {
			t.Fatal("ran twice")
		}
		source["en.json"] = &fstest.MapFile{Data: []byte(`{"k":"two"}`)}
		kick <- struct{}{}
		time.Sleep(time.Second)
		if got := r.For("en").T("k"); got != "two" {
			t.Fatal(got)
		}
		source["en.json"] = &fstest.MapFile{Data: []byte(`{`)}
		kick <- struct{}{}
		time.Sleep(time.Second)
		if reports.Load() != 2 || r.For("en").T("k") != "two" {
			t.Fatal("broken reload", reports.Load())
		}
		kick <- struct{}{}
		synctest.Wait() // debouncing
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		// Without OnError the problem is logged.
		r.opts.OnError = nil
		r.report(errors.New("logged"))
		ctx, cancel = context.WithCancel(t.Context())
		cancel()
		if err := r.Run(ctx); err != nil {
			t.Fatal(err)
		}
	})
}
