package glot

import (
	"encoding/json/v2"
	"math"
	"strconv"
	"strings"
	"testing"
)

// samples expands the "@integer" or "@decimal" list of a CLDR rule, where
// "a~b" steps by the precision of a and "…" says the list goes on.
func samples(t *testing.T, list string) []string {
	var out []string
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(item)
		if item == "…" || item == "..." || item == "" {
			continue
		}
		lo, hi, ok := strings.Cut(item, "~")
		if !ok {
			out = append(out, item)
			continue
		}
		decimals := 0
		if _, frac, ok := strings.Cut(lo, "."); ok {
			decimals = len(frac)
		}
		scale := math.Pow10(decimals)
		from, err1 := strconv.ParseFloat(lo, 64)
		to, err2 := strconv.ParseFloat(hi, 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("bad sample range %q", item)
		}
		for n := int64(math.Round(from * scale)); n <= int64(math.Round(to*scale)); n++ {
			out = append(out, strconv.FormatFloat(float64(n)/scale, 'f', decimals, 64))
		}
	}
	return out
}

func TestPluralSamples(t *testing.T) {
	var file pluralFile
	if err := json.Unmarshal(pluralData, &file); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for lang, forms := range file.Supplemental.Cardinal {
		rules := rulesFor(lang)
		for c := range numCategories {
			text, ok := forms["pluralRule-count-"+categoryNames[c]]
			if !ok {
				continue
			}
			for _, section := range strings.Split(text, "@")[1:] {
				kind, list, _ := strings.Cut(section, " ")
				for _, sample := range samples(t, list) {
					o, ok := decimalOperands(sample)
					if !ok {
						t.Fatalf("%s: cannot read sample %q", lang, sample)
					}
					if got := rules.category(o); got != c {
						t.Errorf("%s: %s = %s, want %s", lang, sample, categoryNames[got], categoryNames[c])
					}
					checked++
					if kind == "integer" && !strings.ContainsAny(sample, "ce") {
						n, _ := strconv.Atoi(sample)
						o, _ := countOperands(n)
						if got := rules.category(o); got != c {
							t.Errorf("%s: int %d = %s, want %s", lang, n, categoryNames[got], categoryNames[c])
						}
					}
				}
			}
		}
		if len(forms) > int(numCategories) {
			t.Errorf("%s has unknown categories", lang)
		}
	}
	t.Logf("%d languages, %d samples", len(file.Supplemental.Cardinal), checked)
	if len(file.Supplemental.Cardinal) < 200 || checked < 10000 {
		t.Errorf("too little data: %d samples", checked)
	}
}

func TestRulesFor(t *testing.T) {
	if rulesFor("en-GB") != rulesFor("en") || rulesFor("pt-PT") == rulesFor("pt") || rulesFor("xx") != nil {
		t.Error("wrong rules")
	}
	if got := rulesFor("xx").category(intOperands(1)); got != catOther {
		t.Error("unknown language", got)
	}
}

func TestOperands(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want operands
		ok   bool
	}{
		{"1", operands{i: 1}, true},
		{"-1.50", operands{i: 1, f: 50, t: 5, v: 2, w: 1}, true},
		{"+2.0", operands{i: 2, v: 1}, true},
		{"1.2c6", operands{i: 1200000, e: 6}, true},
		{"1.0000001c6", operands{i: 1000000, f: 1, t: 1, v: 1, w: 1, e: 6}, true},
		{"10000000000000000000001", operands{i: operandLimit + 1}, true},
		{"", operands{}, false},
		{"1.", operands{}, false},
		{"a", operands{}, false},
		{"1.a", operands{}, false},
		{"1c99", operands{}, false},
		{"1cx", operands{}, false},
		{"1.xc3", operands{}, false},
	} {
		got, ok := decimalOperands(tc.in)
		if ok != tc.ok || ok && got != tc.want {
			t.Errorf("%q = %+v %v", tc.in, got, ok)
		}
	}
}

func TestCountOperands(t *testing.T) {
	type named int
	type unsigned uint8
	type ratio float32
	for _, v := range []any{1, int64(1), int32(1), uint(1), uint64(1), uint32(1), 1.0, float32(1), "1", named(1), unsigned(1), ratio(1), -1, int8(-1)} {
		o, ok := countOperands(v)
		if !ok || rulesFor("en").category(o) != catOne {
			t.Errorf("%T(%v): %+v %v", v, v, o, ok)
		}
	}
	for _, v := range []any{nil, true, math.NaN(), math.Inf(1), "x", struct{}{}} {
		if _, ok := countOperands(v); ok {
			t.Errorf("%v accepted", v)
		}
	}
	if o, ok := countOperands(int64(math.MinInt64)); !ok || o.i == 0 {
		t.Error("MinInt64")
	}
	if o, _ := countOperands("1.0"); rulesFor("en").category(o) != catOther {
		t.Error("visible fraction ignored")
	}
}

func TestPluralAllocations(t *testing.T) {
	rules := rulesFor("ru")
	n := 0
	if allocs := testing.AllocsPerRun(100, func() {
		n += 1001
		o, _ := countOperands(n)
		rules.category(o)
	}); allocs != 0 {
		t.Error("allocations", allocs)
	}
}

func TestParseRuleErrors(t *testing.T) {
	for _, rule := range []string{"n", "n % 0 = 1", "n % x = 1", "q = 1", "n > 1", "n = a", "n = 1..a", "n = 2..1"} {
		if _, err := parseRule(rule); err == nil {
			t.Errorf("%q accepted", rule)
		}
	}
}
