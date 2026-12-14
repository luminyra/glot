package glot

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Options configures [Load].
type Options struct {
	// Default is the locale that serves a request no other locale can, and
	// that holds every key. It must be one of the loaded locales, or share
	// the language and script of one. Empty means "en".
	Default string
	// Decode decodes the files that are not .json into a map[string]any,
	// such as toml.Unmarshal of github.com/luminyra/codec/toml. Files ending
	// in .json are always decoded with encoding/json.
	Decode func([]byte, any) error
	// NoBuiltin leaves out the messages of [Builtin], which are otherwise
	// loaded before the sources.
	NoBuiltin bool
	// OnMissing receives each message that could not be served as asked: a
	// key that no locale has or that only another language has, and a
	// message whose parameter was not given. It is called once for each
	// distinct [Missing], for at most 256 of them, so requests cannot flood
	// it. Keys under "field/" and "veto/format/" are optional and never
	// reported. Nil logs with slog.Default at level Warn. It may be called
	// from several goroutines.
	OnMissing func(Missing)
	// OnError receives the errors of the reloads that a [Reloader] runs. Nil
	// logs them with slog.Default at level Warn.
	OnError func(error)
}

// locale holds the messages of one language tag.
type locale struct {
	tag       string
	lang      string
	script    string // effective script
	region    string
	messages  map[string]*message
	rules     *pluralRules
	separator string
}

// Load reads [Builtin], unless opts.NoBuiltin, and then the message files of
// sources, in order; a later message
// replaces an earlier one with the same locale and key. Every file at the top
// level of a source is a locale file named after its language tag, such as
// zh-CN.toml or en.json; directories and dot files are ignored. Use fs.Sub
// for files that embed.FS holds in a subdirectory.
//
// A file holds strings and tables. Nested tables join their keys with ".",
// and a table whose keys are all plural categories (zero, one, two, few,
// many, other), with "other" among them, is a plural message.
func Load(opts Options, sources ...fs.FS) (*Bundle, error) {
	name, ok := Canonical(cmp.Or(opts.Default, "en"))
	if !ok {
		return nil, fmt.Errorf("glot: invalid default locale %q", opts.Default)
	}
	locales := make(map[string]*locale)
	if !opts.NoBuiltin {
		if err := loadSource(opts, Builtin(), locales); err != nil {
			return nil, err
		}
	}
	for n, source := range sources {
		if source == nil {
			return nil, fmt.Errorf("glot: source %d is nil", n)
		}
		if _, again := source.(builtinFS); again && !opts.NoBuiltin {
			continue // loaded first, so that the other sources override it
		}
		if err := loadSource(opts, source, locales); err != nil {
			return nil, err
		}
	}
	if len(locales) == 0 {
		return nil, errors.New("glot: no locale files")
	}
	return newBundle(name, locales, &reporter{report: opts.OnMissing})
}

func loadSource(opts Options, source fs.FS, locales map[string]*locale) error {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return fmt.Errorf("glot: %w", err)
	}
	seen := make(map[string]string)
	directories := false
	for _, entry := range entries {
		file := entry.Name()
		if strings.HasPrefix(file, ".") {
			continue // such as the ..data of a mounted ConfigMap
		}
		// Stat follows the symbolic links of such mounts.
		info, err := fs.Stat(source, file)
		if err != nil {
			return fmt.Errorf("glot: %w", err)
		}
		if info.IsDir() {
			directories = true
			continue
		}
		name, ok := Canonical(strings.TrimSuffix(file, path.Ext(file)))
		if !ok {
			return fmt.Errorf("glot: %s: the file name is not a language tag", file)
		}
		if other, dup := seen[name]; dup {
			return fmt.Errorf("glot: %s and %s hold the same locale", other, file)
		}
		seen[name] = file
		data, err := fs.ReadFile(source, file)
		if err != nil {
			return fmt.Errorf("glot: %w", err)
		}
		var values map[string]any
		switch {
		case path.Ext(file) == ".json":
			err = json.Unmarshal(data, &values)
		case opts.Decode != nil:
			err = opts.Decode(data, &values)
		default:
			err = errors.New("not a .json file and Options.Decode is nil")
		}
		if err != nil {
			return fmt.Errorf("glot: %s: %w", file, err)
		}
		l := locales[name]
		if l == nil {
			l = newLocale(name)
			locales[name] = l
		}
		if err := l.add("", values, make(map[string]bool), 0); err != nil {
			return fmt.Errorf("glot: %s: %w", file, err)
		}
	}
	if len(seen) == 0 && directories {
		return errors.New("glot: a source holds only directories; pass the directory of locale files, for example with fs.Sub")
	}
	return nil
}

func newLocale(name string) *locale {
	var t tag
	t.parse(name)
	lang := string(t.buf[:t.lang])
	return &locale{
		tag: name, lang: lang, script: t.effectiveScript(), region: string(t.region[:t.nr]),
		messages: make(map[string]*message), rules: rulesFor(name), separator: listSeparator(lang),
	}
}

const maxDepth = 32

// add compiles values into l. seen holds the keys of the current file.
func (l *locale) add(prefix string, values map[string]any, seen map[string]bool, depth int) error {
	if depth > maxDepth {
		return errors.New("tables are nested too deeply")
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys) // report the same error each time
	for _, key := range keys {
		if key == "" {
			return fmt.Errorf("empty key under %q", prefix)
		}
		full := prefix + key
		switch v := values[key].(type) {
		case map[string]any:
			if !isPlural(v) {
				if err := l.add(full+".", v, seen, depth+1); err != nil {
					return err
				}
				continue
			}
			m := &message{plural: true}
			for c, name := range categoryNames {
				text, ok := v[name].(string)
				if !ok {
					continue
				}
				t, err := compile(text)
				if err != nil {
					return fmt.Errorf("%s: %w", full, err)
				}
				m.forms[c] = t
			}
			if err := l.set(full, m, seen); err != nil {
				return err
			}
		case string:
			t, err := compile(v)
			if err != nil {
				return fmt.Errorf("%s: %w", full, err)
			}
			m := new(message)
			m.forms[catOther] = t
			if err := l.set(full, m, seen); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: a message is a string or a table, not %T", full, v)
		}
	}
	return nil
}

func (l *locale) set(key string, m *message, seen map[string]bool) error {
	if seen[key] {
		return fmt.Errorf("%s is defined twice", key)
	}
	seen[key] = true
	l.messages[key] = m
	return nil
}

func isPlural(table map[string]any) bool {
	if _, ok := table["other"].(string); !ok {
		return false
	}
	for key, value := range table {
		if _, ok := value.(string); !ok || !slices.Contains(categoryNames[:], key) {
			return false
		}
	}
	return true
}
