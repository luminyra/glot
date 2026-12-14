package glot

import "testing"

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
