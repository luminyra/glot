package glot_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing/fstest"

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
