package glot

import (
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// The CLDR cardinal plural rules, cldr-core/supplemental/plurals.json of
// unicode-org/cldr-json 49.0.0, unmodified. It is under the Unicode License
// V3 in data/LICENSE-UNICODE.
//
//go:embed data/plurals.json
var pluralData []byte

// category is a CLDR plural category.
type category uint8

const (
	catZero category = iota
	catOne
	catTwo
	catFew
	catMany
	catOther
	numCategories
)

var categoryNames = [numCategories]string{"zero", "one", "two", "few", "many", "other"}

// operands are the CLDR plural operands of a number.
type operands struct {
	i       uint64 // integer digits; large values keep their low 18 digits
	f, t    uint64 // fraction digits with and without trailing zeros
	v, w, e int    // their lengths, and the compact exponent
}

const operandLimit = 1_000_000_000_000_000_000 // 1e18, a multiple of every CLDR modulus

func reduce(i uint64) uint64 {
	if i >= operandLimit {
		// Stay large, so that i = 1 does not match, and keep the remainders.
		return operandLimit + i%operandLimit
	}
	return i
}

func intOperands(i uint64) operands { return operands{i: reduce(i)} }

// decimalOperands reads a decimal number such as "-1.50" or, with CLDR's
// compact exponent, "1.2c6". It reports false for other text.
func decimalOperands(s string) (operands, bool) {
	var o operands
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		s = s[1:]
	}
	if at := strings.IndexAny(s, "ce"); at >= 0 {
		e, err := strconv.ParseUint(s[at+1:], 10, 8)
		if err != nil || e > 30 {
			return o, false
		}
		s, o.e = s[:at], int(e)
	}
	whole, frac, dot := strings.Cut(s, ".")
	if whole == "" || dot && frac == "" {
		return o, false
	}
	push := func(c byte) bool {
		if c < '0' || c > '9' {
			return false
		}
		o.i = reduce(o.i*10 + uint64(c-'0'))
		return true
	}
	for i := range len(whole) {
		if !push(whole[i]) {
			return o, false
		}
	}
	for range o.e {
		c := byte('0')
		if frac != "" {
			c, frac = frac[0], frac[1:]
		}
		if !push(c) {
			return o, false
		}
	}
	for i := range len(frac) {
		c := frac[i]
		if c < '0' || c > '9' {
			return o, false
		}
		if o.v < 18 {
			o.v++
			o.f = o.f*10 + uint64(c-'0')
		}
	}
	o.t, o.w = o.f, o.v
	for o.w > 0 && o.t%10 == 0 {
		o.t /= 10
		o.w--
	}
	return o, true
}

func floatOperands(f float64, bits int) (operands, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return operands{}, false
	}
	var buf [400]byte
	text := strconv.AppendFloat(buf[:0], math.Abs(f), 'f', -1, bits)
	return decimalOperands(string(text))
}

// relation is one comparison, such as "n % 100 != 11..19".
type relation struct {
	operand byte
	mod     uint64
	not     bool
	ranges  [][2]uint64
}

func (r *relation) match(o operands) bool {
	var x uint64
	switch r.operand {
	case 'n':
		if o.t != 0 {
			return r.not // a fraction is in no range of integers
		}
		x = o.i
	case 'i':
		x = o.i
	case 'v':
		x = uint64(o.v)
	case 'w':
		x = uint64(o.w)
	case 'f':
		x = o.f
	case 't':
		x = o.t
	case 'e', 'c':
		x = uint64(o.e)
	}
	if r.mod != 0 {
		x %= r.mod
	}
	for _, rg := range r.ranges {
		if x >= rg[0] && x <= rg[1] {
			return !r.not
		}
	}
	return r.not
}

// pluralRules holds the rules of one language: each category but other is a
// disjunction of conjunctions.
type pluralRules [catOther][][]relation

func (p *pluralRules) category(o operands) category {
	if p == nil {
		return catOther
	}
	for c := range catOther {
		for _, and := range p[c] {
			ok := true
			for i := range and {
				if !and[i].match(o) {
					ok = false
					break
				}
			}
			if ok {
				return c
			}
		}
	}
	return catOther
}

type pluralFile struct {
	Supplemental struct {
		Cardinal map[string]map[string]string `json:"plurals-type-cardinal"`
	} `json:"supplemental"`
}

var allRules = sync.OnceValue(func() map[string]*pluralRules {
	var file pluralFile
	if err := json.Unmarshal(pluralData, &file); err != nil {
		panic("glot: embedded plural rules: " + err.Error())
	}
	rules := make(map[string]*pluralRules, len(file.Supplemental.Cardinal))
	for lang, forms := range file.Supplemental.Cardinal {
		p := new(pluralRules)
		for c := range catOther {
			text, _, _ := strings.Cut(forms["pluralRule-count-"+categoryNames[c]], "@")
			if text = strings.TrimSpace(text); text == "" {
				continue
			}
			parsed, err := parseRule(text)
			if err != nil {
				panic("glot: embedded plural rules: " + lang + ": " + err.Error())
			}
			p[c] = parsed
		}
		rules[lang] = p
	}
	return rules
})

// parseRule reads a CLDR plural condition without its samples.
func parseRule(text string) ([][]relation, error) {
	var or [][]relation
	for alternative := range strings.SplitSeq(text, " or ") {
		var and []relation
		for condition := range strings.SplitSeq(alternative, " and ") {
			fields := strings.Fields(condition)
			var r relation
			if len(fields) == 5 && fields[1] == "%" {
				mod, err := strconv.ParseUint(fields[2], 10, 64)
				if err != nil || mod == 0 {
					return nil, fmt.Errorf("bad modulus in %q", condition)
				}
				r.mod = mod
				fields = []string{fields[0], fields[3], fields[4]}
			}
			if len(fields) != 3 || len(fields[0]) != 1 || !strings.Contains("nivwftce", fields[0]) ||
				fields[1] != "=" && fields[1] != "!=" {
				return nil, fmt.Errorf("unsupported condition %q", condition)
			}
			r.operand, r.not = fields[0][0], fields[1] == "!="
			for part := range strings.SplitSeq(fields[2], ",") {
				lo, hi, ok := strings.Cut(part, "..")
				if !ok {
					hi = lo
				}
				from, err1 := strconv.ParseUint(lo, 10, 64)
				to, err2 := strconv.ParseUint(hi, 10, 64)
				if err1 != nil || err2 != nil || from > to {
					return nil, fmt.Errorf("bad range in %q", condition)
				}
				r.ranges = append(r.ranges, [2]uint64{from, to})
			}
			and = append(and, r)
		}
		or = append(or, and)
	}
	return or, nil
}

// rulesFor returns the rules of a canonical tag: those of the tag itself,
// such as pt-PT, or else of its language. It returns nil, which puts every
// number in "other", for a language CLDR does not list.
func rulesFor(name string) *pluralRules {
	rules := allRules()
	for {
		if p, ok := rules[name]; ok {
			return p
		}
		parent, _, found := strings.CutLast(name, "-")
		if !found {
			return nil
		}
		name = parent
	}
}
