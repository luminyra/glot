package glot

import (
	"context"
	"testing"
	"testing/fstest"
)

func BenchmarkFor(b *testing.B) {
	bundle := load(b, Options{}, Builtin())
	for _, bm := range []struct{ name, header string }{
		{"Exact", "zh-CN"},
		{"Browser", "zh-CN,zh;q=0.9,en;q=0.8,en-US;q=0.7"},
		{"Default", ""},
	} {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				bundle.For(bm.header)
			}
		})
	}
}

func BenchmarkT(b *testing.B) {
	l := load(b, Options{}, Builtin()).For("zh")
	b.Run("Plain", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			l.T("veto/REQUIRED")
		}
	})
	b.Run("Plural", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			l.T("veto/TOO_SHORT", "count", 12)
		}
	})
}

func BenchmarkPlural(b *testing.B) {
	rules := rulesFor("ru")
	b.ReportAllocs()
	for b.Loop() {
		o, _ := countOperands(1022)
		rules.category(o)
	}
}

func BenchmarkLoad(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		load(b, Options{}, Builtin())
	}
}

// BenchmarkRun measures one notification through Reloader.Run to the report
// of the failed reload it causes, with a debounce too short to matter.
func BenchmarkRun(b *testing.B) {
	source := files("en.json", `{"k":"one"}`)
	reloaded := make(chan struct{}, 1)
	r, err := NewReloader(Options{NoBuiltin: true, OnError: func(error) { reloaded <- struct{}{} }}, source)
	if err != nil {
		b.Fatal(err)
	}
	r.debounce = 1
	source["en.json"] = &fstest.MapFile{Data: []byte(`{`)}
	ready := make(chan func(), 1)
	ctx, cancel := context.WithCancel(b.Context())
	done := make(chan error)
	go func() {
		done <- r.Run(ctx, func(ctx context.Context, notify func()) error { ready <- notify; <-ctx.Done(); return nil })
	}()
	notify := <-ready
	b.ReportAllocs()
	for b.Loop() {
		notify()
		<-reloaded
	}
	cancel()
	if err := <-done; err != nil {
		b.Fatal(err)
	}
}
