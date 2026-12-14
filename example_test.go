package glot_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing/fstest"
	"time"

	"github.com/luminyra/glot"
)

// The files of an application, usually an embed.FS or os.DirFS.
var locales = fstest.MapFS{
	"en.json": {Data: []byte(`{
		"greeting": "Hello, {name}!",
		"cart": {"one": "{count} item", "other": "{count} items"}
	}`)},
	"zh-CN.json": {Data: []byte(`{
		"greeting": "你好，{name}！",
		"cart": {"other": "{count} 件商品"}
	}`)},
}

func Example() {
	bundle, err := glot.Load(glot.Options{Default: "en"}, locales)
	if err != nil {
		panic(err)
	}
	for _, header := range []string{"en-US,en;q=0.9", "zh-CN,zh;q=0.9", "zh-TW"} {
		l := bundle.For(header)
		fmt.Println(l.Language(), l.T("greeting", "name", "Ann"), l.T("cart", "count", 2))
	}
	// Output:
	// en Hello, Ann! 2 items
	// zh-CN 你好，Ann！ 2 件商品
	// en Hello, Ann! 2 items
}

func ExampleBundle_Translate() {
	bundle, err := glot.Load(glot.Options{})
	if err != nil {
		panic(err)
	}
	fmt.Println(bundle.Translate("zh", "veto/TOO_SHORT", map[string]any{"count": 12}))
	_, ok := bundle.Translate("zh", "veto/TOO_SHORT", nil) // count is not given: logged once
	fmt.Println(ok)
	// Output:
	// 至少需要 12 个字符 true
	// false
}

func ExampleBundle_Middleware() {
	bundle, err := glot.Load(glot.Options{}, locales)
	if err != nil {
		panic(err)
	}
	h := bundle.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, glot.FromContext(r.Context()).T("greeting", "name", "Bo"))
	}))
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Language", "zh")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	fmt.Println(w.Body, w.Header().Get("Vary"))
	// Output: 你好，Bo！ Accept-Language
}

func ExampleBundle_Check() {
	bundle, err := glot.Load(glot.Options{NoBuiltin: true}, fstest.MapFS{
		"en.json":    {Data: []byte(`{"greeting": "Hello, {name}!", "bye": "Bye"}`)},
		"zh-CN.json": {Data: []byte(`{"greeting": "你好！"}`)},
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(bundle.Check())
	// Output:
	// glot: 2 translation issues
	// zh-CN: bye: missing
	// zh-CN: greeting: placeholders (default has [name], locale has [])
}

func ExampleBundle_Require() {
	bundle, err := glot.Load(glot.Options{NoBuiltin: true}, fstest.MapFS{
		"en.json": {Data: []byte(`{"shop.example.com/CLOSED": "Order {id} is closed."}`)},
	})
	if err != nil {
		panic(err)
	}
	// trans.Messages returns this map for declared errors.
	fmt.Println(bundle.Require(map[string]map[string]any{
		"shop.example.com/CLOSED": {"id": 0},
		"shop.example.com/BUSY":   {},
	}))
	// Output:
	// glot: 1 translation issues
	// en: shop.example.com/BUSY: missing
}

// A Reloader serves the bundle that is current, so a reload changes the
// translations without a restart. The trigger here waits for a signal from
// the example; conf.Poll and conf.Signal fit the same place.
func ExampleReloader_Run() {
	files := fstest.MapFS{
		"en.json": {Data: []byte(`{"greeting": "Hello, {name}!"}`)},
	}
	reloader, err := glot.NewReloader(glot.Options{Default: "en"}, files)
	if err != nil {
		panic(err)
	}
	fmt.Println(reloader.For("en").T("greeting", "name", "Ann"))

	edited := make(chan struct{})
	trigger := func(ctx context.Context, notify func()) error {
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-edited:
				notify()
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- reloader.Run(ctx, trigger) }()

	// The example changes the file, then signals; the sends order the write
	// before the reload.
	files["en.json"] = &fstest.MapFile{Data: []byte(`{"greeting": "Welcome back, {name}!"}`)}
	before := reloader.Bundle()
	edited <- struct{}{}
	for reloader.Bundle() == before {
		time.Sleep(time.Millisecond)
	}
	fmt.Println(reloader.For("en").T("greeting", "name", "Ann"))

	cancel()
	fmt.Println(<-done)
	// Output:
	// Hello, Ann!
	// Welcome back, Ann!
	// <nil>
}

// decodeProperties reads the key = value lines of a .properties file, which
// Options.Decode gets for the files that do not end in .json.
func decodeProperties(data []byte, v any) error {
	target, ok := v.(*map[string]any)
	if !ok {
		return errors.New("decodeProperties: want *map[string]any")
	}
	values := map[string]any{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			return fmt.Errorf("line %q has no =", line)
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	*target = values
	return nil
}

// Options.Decode loads the files that do not end in .json, here a simple
// properties format; the file name still gives the locale.
func ExampleOptions_Decode() {
	bundle, err := glot.Load(glot.Options{Default: "en", Decode: decodeProperties}, fstest.MapFS{
		"en.properties":    {Data: []byte("# English\ngreeting = Hello, {name}!\n")},
		"zh-CN.properties": {Data: []byte("greeting = 你好，{name}！\n")},
	})
	if err != nil {
		panic(err)
	}
	for _, header := range []string{"en", "zh-CN"} {
		l := bundle.For(header)
		fmt.Println(l.Language(), l.T("greeting", "name", "Ann"))
	}
	// Output:
	// en Hello, Ann!
	// zh-CN 你好，Ann！
}
