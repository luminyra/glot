package glot

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// countParam is the parameter that selects a plural form.
const countParam = "count"

// part is a literal followed by a parameter.
type part struct {
	lit, param string
}

// template is a compiled message: parts, then a final literal.
type template struct {
	parts []part
	tail  string
}

// message is a plain message or the plural forms of one.
type message struct {
	plural bool
	forms  [numCategories]*template // only other for a plain message
}

func compile(text string) (*template, error) {
	t := new(template)
	var lit strings.Builder
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '{' && i+1 < len(text) && text[i+1] == '{', c == '}' && i+1 < len(text) && text[i+1] == '}':
			lit.WriteByte(c)
			i++
		case c == '}':
			return nil, fmt.Errorf("unmatched %q in %q; write }} for a brace", "}", text)
		case c == '{':
			end := strings.IndexByte(text[i+1:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unclosed %q in %q; write {{ for a brace", "{", text)
			}
			name := text[i+1 : i+1+end]
			if !validName(name) {
				return nil, fmt.Errorf("invalid parameter name %q in %q", name, text)
			}
			t.parts = append(t.parts, part{lit.String(), name})
			lit.Reset()
			i += end + 1
		default:
			lit.WriteByte(c)
		}
	}
	t.tail = lit.String()
	return t, nil
}

func validName(name string) bool {
	for i := range len(name) {
		c := name[i]
		if !(isAlpha(c) || c == '_' || i > 0 && (c >= '0' && c <= '9' || c == '.')) {
			return false
		}
	}
	return name != ""
}

// args looks parameters up in a map or in a list of name and value pairs.
type args struct {
	params map[string]any
	pairs  []any
}

func (a args) get(name string) (any, bool) {
	if a.params != nil {
		v, ok := a.params[name]
		return v, ok && v != nil
	}
	for i := 0; i+1 < len(a.pairs); i += 2 {
		if key, ok := a.pairs[i].(string); ok && key == name {
			return a.pairs[i+1], a.pairs[i+1] != nil
		}
	}
	return nil, false
}

// render expands m for a and returns the name of the first parameter it
// lacked. Without strict, a missing parameter stays as "{name}"; with it,
// rendering stops and returns no text.
func (l *locale) render(m *message, a args, strict bool) (text, missing string) {
	t := m.forms[catOther]
	if m.plural {
		count, ok := a.get(countParam)
		if !ok {
			if strict {
				return "", countParam
			}
			missing = countParam
		}
		if o, ok := countOperands(count); ok {
			if form := m.forms[l.rules.category(o)]; form != nil {
				t = form
			}
		}
	}
	if len(t.parts) == 0 {
		return t.tail, missing
	}
	var stack [128]byte
	out := stack[:0]
	for _, p := range t.parts {
		out = append(out, p.lit...)
		v, ok := a.get(p.param)
		if !ok {
			if strict {
				return "", p.param
			}
			if missing == "" {
				missing = p.param
			}
			out = append(append(append(out, '{'), p.param...), '}')
			continue
		}
		out = l.appendValue(out, v)
	}
	out = append(out, t.tail...)
	return string(out), missing
}

// appendValue writes a parameter value. Lists are joined as the locale
// writes them.
func (l *locale) appendValue(out []byte, v any) []byte {
	switch v := v.(type) {
	case string:
		return append(out, v...)
	case int:
		return strconv.AppendInt(out, int64(v), 10)
	case int64:
		return strconv.AppendInt(out, v, 10)
	case int32:
		return strconv.AppendInt(out, int64(v), 10)
	case uint:
		return strconv.AppendUint(out, uint64(v), 10)
	case uint64:
		return strconv.AppendUint(out, v, 10)
	case uint32:
		return strconv.AppendUint(out, uint64(v), 10)
	case float64:
		return strconv.AppendFloat(out, v, 'f', -1, 64)
	case float32:
		return strconv.AppendFloat(out, float64(v), 'f', -1, 32)
	case []string:
		for i, s := range v {
			if i > 0 {
				out = append(out, l.separator...)
			}
			out = append(out, s...)
		}
		return out
	case []any:
		for i, item := range v {
			if i > 0 {
				out = append(out, l.separator...)
			}
			out = l.appendValue(out, item)
		}
		return out
	}
	return fmt.Append(out, v)
}

// countOperands returns the plural operands of a count: any integer or
// float, or a decimal string, whose visible fraction digits count, so that
// "1.0" may select another form than 1.
func countOperands(v any) (operands, bool) {
	signed := func(i int64) (operands, bool) {
		if i < 0 {
			return intOperands(uint64(-(i + 1)) + 1), true
		}
		return intOperands(uint64(i)), true
	}
	switch v := v.(type) {
	case nil:
		return operands{}, false
	case int:
		return signed(int64(v))
	case int64:
		return signed(v)
	case int32:
		return signed(int64(v))
	case uint:
		return intOperands(uint64(v)), true
	case uint64:
		return intOperands(v), true
	case uint32:
		return intOperands(uint64(v)), true
	case float64:
		return floatOperands(v, 64)
	case float32:
		return floatOperands(float64(v), 32)
	case string:
		return decimalOperands(v)
	}
	switch r := reflect.ValueOf(v); {
	case r.CanInt():
		return signed(r.Int())
	case r.CanUint():
		return intOperands(r.Uint()), true
	case r.CanFloat():
		return floatOperands(r.Float(), 64)
	}
	return operands{}, false
}

func listSeparator(lang string) string {
	switch lang {
	case "zh", "ja", "yue":
		return "、"
	case "ar", "fa", "ur":
		return "، "
	}
	return ", "
}
