package glot

import "strings"

// maxTag is the longest language tag that is read. Longer input is not a tag.
const maxTag = 64

// tag is a parsed language tag. Extensions and private use are dropped.
type tag struct {
	buf    [maxTag]byte
	n      int // length of the canonical tag in buf
	lang   int // buf[:lang] is the language
	script [4]byte
	region [3]byte
	nr     int // length of region
	sc     bool
}

// parse reads s into t in canonical case: a lower-case language, a
// title-case script, an upper-case region and lower-case variants, joined
// with "-". It accepts "_" as a separator and does not allocate.
func (t *tag) parse(s string) bool {
	*t = tag{}
	if s == "" || len(s) > maxTag {
		return false
	}
	index := 0
	stage := 0 // 0 language, 1 script, 2 region, 3 variants
	for s != "" {
		end := 0
		for end < len(s) && s[end] != '-' && s[end] != '_' {
			if !isAlnum(s[end]) {
				return false
			}
			end++
		}
		part := s[:end]
		if end < len(s) {
			if end == len(s)-1 {
				return false
			}
			s = s[end+1:]
		} else {
			s = ""
		}
		n := len(part)
		if n == 0 || n > 8 {
			return false
		}
		if index == 0 {
			if n < 2 || n > 3 || !allAlpha(part) {
				return false
			}
			t.appendLower(part)
			t.alias()
			t.lang = t.n
			index++
			stage = 1
			continue
		}
		index++
		switch {
		case n == 1: // an extension or private use ends the tag
			return true
		case stage <= 1 && n == 4 && allAlpha(part):
			t.buf[t.n] = '-'
			t.n++
			start := t.n
			t.appendLower(part)
			t.buf[start] -= 'a' - 'A'
			copy(t.script[:], t.buf[start:t.n])
			t.sc = true
			stage = 2
		case stage <= 2 && (n == 2 && allAlpha(part) || n == 3 && allDigit(part)):
			t.buf[t.n] = '-'
			t.n++
			start := t.n
			t.appendLower(part)
			for i := start; i < t.n; i++ {
				if t.buf[i] >= 'a' {
					t.buf[i] -= 'a' - 'A'
				}
			}
			t.nr = copy(t.region[:], t.buf[start:t.n])
			stage = 3
		case n >= 5 || n == 4 && part[0] >= '0' && part[0] <= '9':
			if t.n+1+n > maxTag {
				return false
			}
			t.buf[t.n] = '-'
			t.n++
			t.appendLower(part)
			stage = 3
		default:
			return false
		}
	}
	return true
}

func (t *tag) appendLower(s string) {
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		t.buf[t.n] = c
		t.n++
	}
}

// alias replaces the retired language codes that clients still send.
func (t *tag) alias() {
	switch string(t.buf[:t.n]) {
	case "iw":
		copy(t.buf[:], "he")
	case "in":
		copy(t.buf[:], "id")
	case "ji":
		copy(t.buf[:], "yi")
	}
}

// scripts maps the languages that are not normally written in Latin letters
// to their script.
var scripts = map[string]string{
	"am": "Ethi", "ar": "Arab", "as": "Beng", "be": "Cyrl", "bg": "Cyrl", "bn": "Beng", "bo": "Tibt",
	"ckb": "Arab", "dv": "Thaa", "dz": "Tibt", "el": "Grek", "fa": "Arab", "gu": "Gujr", "he": "Hebr",
	"hi": "Deva", "hy": "Armn", "ja": "Jpan", "ka": "Geor", "kk": "Cyrl", "km": "Khmr", "kn": "Knda",
	"ko": "Kore", "kok": "Deva", "ks": "Arab", "ky": "Cyrl", "lo": "Laoo", "mk": "Cyrl", "ml": "Mlym",
	"mn": "Cyrl", "mr": "Deva", "my": "Mymr", "ne": "Deva", "or": "Orya", "pa": "Guru", "ps": "Arab",
	"ru": "Cyrl", "sa": "Deva", "sd": "Arab", "si": "Sinh", "sr": "Cyrl", "ta": "Taml", "te": "Telu",
	"tg": "Cyrl", "th": "Thai", "ti": "Ethi", "ug": "Arab", "uk": "Cyrl", "ur": "Arab", "yi": "Hebr",
	"yue": "Hant", "zh": "Hans",
}

// effectiveScript returns the script of t: the one it names, or else the one
// its language is normally written in for the region.
func (t *tag) effectiveScript() string {
	if t.sc {
		// Return constants for the common scripts, so as not to allocate.
		switch string(t.script[:]) {
		case "Latn":
			return "Latn"
		case "Hans":
			return "Hans"
		case "Hant":
			return "Hant"
		case "Cyrl":
			return "Cyrl"
		case "Arab":
			return "Arab"
		}
		return string(t.script[:])
	}
	lang := string(t.buf[:t.lang])
	switch region := string(t.region[:t.nr]); {
	case lang == "zh" && (region == "TW" || region == "HK" || region == "MO"):
		return "Hant"
	case lang == "yue" && region == "CN":
		return "Hans"
	case lang == "sr" && (region == "ME" || region == "RO" || region == "RU" || region == "TR"):
		return "Latn"
	case lang == "pa" && region == "PK", lang == "uz" && region == "AF", lang == "az" && region == "IR":
		return "Arab"
	case lang == "az" && region == "RU":
		return "Cyrl"
	}
	if script := scripts[lang]; script != "" {
		return script
	}
	return "Latn"
}

// Canonical returns the canonical form of a language tag, such as "zh-CN"
// for "zh_cn", or false if s is not a language tag. Extensions are dropped.
func Canonical(s string) (string, bool) {
	var t tag
	if !t.parse(s) {
		return "", false
	}
	return string(t.buf[:t.n]), true
}

func isAlnum(c byte) bool { return isAlpha(c) || c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func allAlpha(s string) bool {
	for i := range len(s) {
		if !isAlpha(s[i]) {
			return false
		}
	}
	return true
}

func allDigit(s string) bool {
	return strings.Trim(s, "0123456789") == ""
}
