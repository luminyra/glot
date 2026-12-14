# glot

[![Go Reference](https://pkg.go.dev/badge/github.com/luminyra/glot.svg)](https://pkg.go.dev/github.com/luminyra/glot)
[![CI](https://github.com/luminyra/glot/actions/workflows/ci.yml/badge.svg)](https://github.com/luminyra/glot/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/luminyra/glot)](https://goreportcard.com/report/github.com/luminyra/glot)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/doc/devel/release)

glot (from "polyglot") translates what your service says to people, mainly API error messages and emails, into the reader's language. You write one file of messages per locale; glot picks the locale from `Accept-Language`, fills in the values and chooses the plural form.

- **Plain files.** One file per locale, `en.json` or `zh-CN.toml`, from any `fs.FS`; later sources override earlier ones.
- **The right script.** Chinese script is inferred from the region, and a reader of one script is never served another: `zh-TW` does not get Simplified Chinese.
- **Every language's plurals.** The CLDR cardinal rules of all its languages, checked against every sample in the CLDR data.
- **Named placeholders.** `{name}`, checked when the files load.
- **Ready for errors.** Built-in English and Simplified Chinese for [veto](https://github.com/luminyra/veto)'s rules and [trans](https://github.com/luminyra/trans)'s codes, and trans translates its errors with a glot bundle.
- **Checked in CI.** `Check` reports missing and extra keys, placeholder mismatches and missing plural forms.
- **Reload.** Swap in changed files while the program runs; a broken file keeps the last good messages.
- **Cheap.** Picking a locale does not allocate, and a message without parameters renders in 8 ns. Standard library only.

## Contents

- [When to use it](#when-to-use-it) · [Install](#install) · [Getting started](#getting-started)
- [Common tasks](#common-tasks) · [How it works](#how-it-works) · [Performance](#performance) · [API at a glance](#api-at-a-glance)

## When to use it

glot is for server-side text: error responses, emails, notifications. It suits a program whose translators edit a file per language and whose messages need values and plurals, not much else.

| | glot | `golang.org/x/text/message` | `go-i18n` |
| --- | --- | --- | --- |
| Message files | One per locale, any format you can decode | Generated catalogs from Go source | One or more per locale, JSON, TOML or YAML |
| Placeholders | `{name}` | `Printf` verbs | Go templates |
| Plurals | CLDR cardinal | CLDR cardinal, plus selectors | CLDR cardinal |
| Numbers, dates and currency formatting | No | Numbers and currency | No |
| Gender and select, ordinals | No | Select | No |
| Script-safe matching | Built in | `language.Matcher`, which may offer a related script | `language.Matcher` |
| Dependencies | None | `golang.org/x` | `golang.org/x/text` |

Use `x/text` when you need locale-aware number formatting or its full BCP 47 matching. Use glot when you want small files, strict matching and translated API errors.

glot does not format numbers or dates: pass the text you want shown. It does not escape values either; see [Send an email](#send-an-email).

## Install

```sh
go get github.com/luminyra/glot
```

glot requires Go 1.27 or later and uses the standard library only. The CLDR plural data it embeds is under the Unicode License V3, in [data/LICENSE-UNICODE](data/LICENSE-UNICODE).

## Getting started

Copy this into `main.go` and run it with `go run .`. The files would normally be in a `locales` directory:

```go
package main

import (
	"fmt"
	"log"
	"testing/fstest"

	"github.com/luminyra/glot"
)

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

func main() {
	bundle, err := glot.Load(glot.Options{Default: "en"}, locales)
	if err != nil {
		log.Fatal(err)
	}
	for _, header := range []string{"en-US,en;q=0.9", "zh-CN,zh;q=0.9", "zh-TW"} {
		l := bundle.For(header)
		fmt.Println(l.Language(), l.T("greeting", "name", "Ann"), l.T("cart", "count", 2))
	}
}
```

```text
en Hello, Ann! 2 items
zh-CN 你好，Ann！ 2 件商品
en Hello, Ann! 2 items
```

## Common tasks

### Write message files

```toml
# locales/en.toml
"veto/REQUIRED" = "can't be blank"   # replaces a built-in message

[order]
shipped = "Order {id} is on its way."

[order.items]
one = "{count} item"
other = "{count} items"
```

The file name is the locale. Nested tables join their keys with dots, so these are `order.shipped` and `order.items`. A table whose keys are all plural categories (`zero`, `one`, `two`, `few`, `many`, `other`), including `other`, is a plural message. Write `{{` and `}}` for literal braces. A malformed message fails `Load`, not a request.

`.json` files are always decoded with `encoding/json`. For other formats set `Options.Decode`, for example to `toml.Unmarshal` or `yaml.Unmarshal` of [codec](https://github.com/luminyra/codec):

```go
//go:embed locales
var embedded embed.FS

files, _ := fs.Sub(embedded, "locales")
bundle, err := glot.Load(glot.Options{Default: "en", Decode: toml.Unmarshal}, glot.Builtin(), files)
```

Every file at the top level of a source is a locale file; directories and dot files are ignored.

### Translate

```go
l := bundle.For(user.Language, r.Header.Get("Accept-Language")) // first that matches
l.T("order.shipped", "id", order.ID)                             // the key, if missing
s, ok := l.Lookup("order.items", map[string]any{"count": 3})     // false if missing or a param is not given
```

The `count` parameter selects the plural form. It may be any integer or float, or a decimal string, whose written digits count: in English `"1.0"` is `other`. A list such as `[]string` is joined as the language writes lists.

### Serve HTTP requests

```go
handler = bundle.Middleware(handler) // also sets Vary: Accept-Language

func show(w http.ResponseWriter, r *http.Request) {
	l := glot.FromContext(r.Context())
	fmt.Fprintln(w, l.T("greeting", "name", "Ann"))
}
```

### Translate API errors

A bundle is a `trans.Translator`. trans does the rest for both transports; neither library imports the other:

```go
bundle, err := glot.Load(glot.Options{Default: "en"}, glot.Builtin(), files)

// gRPC handlers and validation, including the gateway's calls to them.
unary, stream := mw.ServerChain(mw.Recover(logger), mw.Localize(bundle))
endpoint := rpc.NewEndpoint(":9090", rpc.Options{UnaryInterceptors: unary, StreamInterceptors: stream})

// HTTP: trans.WriteError and the gateway's own errors, such as 404.
gw := rest.Mount(endpoint, rest.Options{})
handler := trans.Chain(gw, trans.Localize(bundle))
```

Your own files hold the messages of your business reasons, with `trans.Params` for their values:

```toml
# errs.Wrap(errOrderNotFound, "load", trans.Params("id", id))
"orders.example.com/ORDER_NOT_FOUND" = "Order {id} was not found."
```

```text
GET /v1/orders            Accept-Language: zh-CN
400 {"detail":"name 为必填项; email 必须是有效的邮箱地址", ...}
```

The gateway copies `Accept-Language` into the `accept-language` metadata that `mw.Localize` reads, so a service behind it needs no further wiring. See [trans: Translate error messages](https://github.com/luminyra/trans#translate-error-messages) for the keys and the rules.

`Builtin` holds `veto/<REASON>` for every veto rule and `trans/<CODE>` for every canonical code, plus `trans/HTTP_405`, `HTTP_413` and `HTTP_415`, in `en` and `zh-CN`. To override a built-in message, define the same key in a later source. To add a language, give it these keys.

### Send an email

Emails are sent outside a request, so pick the locale from what you stored about the user:

```go
l := bundle.For(user.Language) // "zh-CN", saved at sign-up
subject := l.T("mail.reset.subject", "app", "Acme")
body := l.T("mail.reset.body", "name", user.Name, "minutes", 30)
```

Values are inserted as they are. In HTML mail, render through `html/template`, which escapes the whole result, rather than concatenating a translated string into markup:

```go
tmpl.Execute(w, map[string]string{"Body": l.T("mail.reset.body", "name", user.Name)})
```

For long emails, a template per locale is often easier to translate than many keys: choose it by `l.Language()`.

### Check translations in CI

```go
func TestTranslations(t *testing.T) {
	bundle, err := glot.Load(glot.Options{Default: "en"}, glot.Builtin(), os.DirFS("locales"))
	if err != nil {
		t.Fatal(err)
	}
	if err := bundle.Check(); err != nil {
		t.Error(err)
	}
}
```

```text
glot: 2 translation issues
zh-CN: bye: missing
zh-CN: greeting: placeholders (default has [name], locale has [])
```

`Check` compares every locale with the default one. A regional locale such as `en-GB` may hold only what differs from `en`.

### Reload while running

```go
messages, err := glot.NewReloader(glot.Options{Default: "en"}, glot.Builtin(), os.DirFS("locales"))

app.Add(srv.Worker("glot", func(ctx context.Context) error {
	return messages.Run(ctx, conf.Signal(syscall.SIGHUP), conf.Every(time.Minute))
}))
handler := trans.Chain(gw, trans.Localize(messages))
```

A `Reloader` has `For`, `Translate` and `Middleware`, so it goes where a bundle does. A reload that fails keeps the current messages and reports the error to `Options.OnError`, or logs it. `Run` takes any `func(context.Context, func()) error`, which the triggers of [conf](https://github.com/luminyra/conf) are; glot does not import conf. `conf.Poll` watches one file.

## How it works

**Matching.** Tags are canonicalized, so `zh_cn` is `zh-CN`. A tag without a script gets the one its language is written in: Chinese is Simplified (`Hans`) except in Taiwan, Hong Kong and Macao (`Hant`), and Serbian, Punjabi, Uzbek and Azerbaijani depend on the region too. For each range of `Accept-Language`, by quality, glot takes the same tag, then a locale of the same language and script; the first range that finds one wins. A locale without a region comes first, then the usual region (`zh-CN`, `zh-TW`, `en-US`, `pt-BR`). `q=0` excludes a language, and `*` means the default. When nothing matches, the default serves. So a `zh-TW` reader of a bundle with only `en` and `zh-CN` gets English, unless the default is Chinese.

**Fallback.** A key that the locale lacks is looked up in the other locales of its language and script, then in the default. Plural rules follow the locale whose message is used.

**Plurals.** The rules come from CLDR 49 (`cldr-core/supplemental/plurals.json`), embedded as published. A language CLDR does not list uses `other`. Ordinals are not supported.

**Input.** At most 1,024 bytes and 32 ranges of an `Accept-Language` value are read; malformed ranges are skipped.

**Concurrency.** A bundle never changes after `Load`. A `Reloader` swaps whole bundles atomically.

## Performance

Measured with the benchmarks in this repository (`make bench`; Go 1.27, darwin/arm64, Apple M4, median of 6 runs).

| Operation | Time | Allocations |
| --- | --- | --- |
| `For` with an exact tag | 49 ns | 0 |
| `For` with a browser's four ranges | 132 ns | 0 |
| `For` without a preference | 1.8 ns | 0 |
| `T`, message without parameters | 7.7 ns | 0 |
| `T`, plural message with a count | 30 ns | 1 |
| Choosing a Russian plural form | 14 ns | 0 |
| `Load` of the built-in messages | 32 µs | 688 |

The one allocation of a rendered message is the string it returns.

## API at a glance

| | API |
| --- | --- |
| Loading | `Load`, `Options`, `Builtin` |
| Bundle | `For`, `Translate`, `Check`, `Languages`, `Middleware` |
| Localizer | `T`, `Lookup`, `Language`, `NewContext`, `FromContext` |
| Reload | `NewReloader`, `Reloader.Reload`, `Run`, `Bundle`, `For`, `Translate`, `Middleware` |
| Checking | `CheckError`, `Issue`, `IssueKind` |
| Tags | `Canonical` |

Run `go doc -all .` to view the API and `make examples` to execute the examples.

## Works with

- [trans](https://github.com/luminyra/trans) translates API errors with a bundle or a reloader.
- [veto](https://github.com/luminyra/veto) violations carry the params that the built-in messages use.
- [codec](https://github.com/luminyra/codec) decodes TOML and YAML message files.
- [conf](https://github.com/luminyra/conf) triggers reloads.

## Versioning

glot follows [Semantic Versioning](https://semver.org). Before 1.0, minor versions may change the API; [CHANGELOG.md](CHANGELOG.md) says what changed.

## Contributing

Issues and pull requests are welcome. Run `make check` before sending a change. To update the plural data, copy `plurals.json` from a new [cldr-json](https://github.com/unicode-org/cldr-json) release tag and run the tests, which check every sample.
