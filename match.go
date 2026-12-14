package glot

import "strings"

// Limits on an Accept-Language value, which comes from clients.
const (
	maxHeader = 1024
	maxRanges = 32
)

type acceptRange struct {
	text string
	q    int // thousandths
}

// parseAccept splits header into ranges, ordered by descending quality with
// ties in header order. It reads at most maxHeader bytes and maxRanges
// ranges into ranges and returns how many it stored. Malformed ranges are
// skipped.
func parseAccept(header string, ranges *[maxRanges]acceptRange) int {
	if len(header) > maxHeader {
		// Drop the range the cut would leave incomplete.
		header = header[:maxHeader+1]
		header = header[:max(strings.LastIndexByte(header, ','), 0)]
	}
	count := 0
	for header != "" && count < maxRanges {
		var item string
		item, header, _ = strings.Cut(header, ",")
		text, params, _ := strings.Cut(item, ";")
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		q, ok := quality(params)
		if !ok {
			continue
		}
		i := count
		for i > 0 && ranges[i-1].q < q {
			ranges[i] = ranges[i-1]
			i--
		}
		ranges[i] = acceptRange{text, q}
		count++
	}
	return count
}

// quality returns the q parameter in thousandths, 1000 without one.
func quality(params string) (int, bool) {
	for params != "" {
		var param string
		param, params, _ = strings.Cut(params, ";")
		name, value, ok := strings.Cut(param, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 5 || value[0] != '0' && value[0] != '1' {
			return 0, false
		}
		q := int(value[0]-'0') * 1000
		if len(value) > 1 {
			if value[1] != '.' {
				return 0, false
			}
			scale := 100
			for _, c := range []byte(value[2:]) {
				if c < '0' || c > '9' {
					return 0, false
				}
				q += int(c-'0') * scale
				scale /= 10
			}
		}
		return q, q <= 1000
	}
	return 1000, true
}

// match returns the localizer for an Accept-Language value, or nil if none
// of its ranges can be served.
func (b *Bundle) match(header string) *Localizer {
	var ranges [maxRanges]acceptRange
	n := parseAccept(header, &ranges)
	accepted, refused := 0, 0
	for i := range n {
		if ranges[i].q > 0 {
			accepted++
		} else {
			refused++
		}
	}
	excluded := func(l *Localizer) bool {
		for i := accepted; i < accepted+refused; i++ {
			if rangeCovers(ranges[i].text, l.tag) {
				return true
			}
		}
		return false
	}
	for i := range accepted {
		if ranges[i].text == "*" {
			if refused == 0 || !excluded(b.fallback) {
				return b.fallback
			}
			for _, l := range b.localizers {
				if !excluded(l) {
					return l
				}
			}
			continue
		}
		if l := b.lookupTag(ranges[i].text); l != nil && (refused == 0 || !excluded(l)) {
			return l
		}
	}
	return nil
}

// rangeCovers reports whether the language range r names the tag name or a more
// general form of it, as "en" does "en-GB".
func rangeCovers(r, name string) bool {
	var t tag
	if !t.parse(r) {
		return false
	}
	c := string(t.buf[:t.n])
	return name == c || len(name) > len(c) && name[:len(c)] == c && name[len(c)] == '-'
}

// lookupTag returns the localizer for one language tag: the same tag, or
// else one in the same language and script.
func (b *Bundle) lookupTag(s string) *Localizer {
	var t tag
	if !t.parse(s) {
		return nil
	}
	script := t.effectiveScript()
	if l := b.exact[string(t.buf[:t.n])]; l != nil {
		return l
	}
	// The same language and region without a script, such as zh-CN for
	// zh-Hans-CN, comes before other regions.
	if t.sc && t.nr > 0 {
		var region [maxTag]byte
		r := append(append(append(region[:0], t.buf[:t.lang]...), '-'), t.region[:t.nr]...)
		if l := b.exact[string(r)]; l != nil && l.script == script {
			return l
		}
	}
	var key [maxTag]byte
	return b.scripts[string(append(append(append(key[:0], t.buf[:t.lang]...), '-'), script...))]
}
