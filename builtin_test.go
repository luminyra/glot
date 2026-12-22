package glot

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// keysFile lists the keys that veto and trans look up. TestProducedKeys keeps
// it equal to their sources.
const keysFile = "testdata/keys.txt"

// producedKeys reads the keys out of the sources of veto and trans, which
// stand beside this module: every reason they give a violation or an error
// detail, every code, every JSON type name, and every "veto/" or "trans/"
// key that trans writes out.
func producedKeys(t *testing.T) []string {
	keys := make(map[string]bool)
	literal := func(e ast.Expr) string {
		if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
			s, _ := strconv.Unquote(l.Value)
			return s
		}
		return ""
	}
	reason := func(prefix, name string) {
		if name != "" && strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") == "" {
			keys[prefix+name] = true
		}
	}
	visit := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			if f, ok := n.Fun.(*ast.Ident); ok && len(n.Args) > 0 {
				switch f.Name {
				case "violation", "violationWith", "Fail", "FailParams":
					reason("veto/", literal(n.Args[0]))
				}
			}
		case *ast.CompositeLit:
			fields := make(map[string]string)
			for _, element := range n.Elts {
				if kv, ok := element.(*ast.KeyValueExpr); ok {
					if name, ok := kv.Key.(*ast.Ident); ok {
						fields[name.Name] = literal(kv.Value)
					}
				}
			}
			if domain := fields["Domain"]; domain != "" {
				reason(domain+"/", fields["Reason"])
			} else {
				reason("veto/", fields["Reason"])
			}
		case *ast.AssignStmt:
			for i, left := range n.Lhs {
				if s, ok := left.(*ast.SelectorExpr); ok && s.Sel.Name == "Reason" && len(n.Rhs) == len(n.Lhs) {
					reason("veto/", literal(n.Rhs[i]))
				}
			}
		case *ast.ValueSpec:
			if len(n.Names) == 1 && n.Names[0].Name == "codeNames" {
				for _, element := range n.Values[0].(*ast.CompositeLit).Elts {
					if name := literal(element.(*ast.KeyValueExpr).Value); name != "OK" {
						keys["trans/"+name] = true
					}
				}
				return false
			}
		case *ast.FuncDecl:
			if n.Name.Name == "jsonTypeName" {
				ast.Inspect(n.Body, func(node ast.Node) bool {
					if r, ok := node.(*ast.ReturnStmt); ok && literal(r.Results[0]) != "" {
						keys["veto/type/"+literal(r.Results[0])] = true
					}
					return true
				})
			}
		case *ast.BasicLit:
			s := literal(n)
			if (strings.HasPrefix(s, "veto/") || strings.HasPrefix(s, "trans/")) &&
				!strings.HasSuffix(s, "/") && !strings.HasSuffix(s, "_") && !strings.ContainsAny(s, " <") {
				keys[s] = true
			}
		}
		return true
	}
	for _, root := range []string{"../veto", "../trans"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if name := entry.Name(); entry.IsDir() && (name == "examples" || name == "proto" || name == ".git") {
				return filepath.SkipDir
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, visit)
			return nil
		})
		if errors.Is(err, fs.ErrNotExist) {
			t.Skipf("%s is not beside this module; %s was checked instead", root, keysFile)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// Statuses whose message differs from their code's own.
	for _, status := range []string{"405", "408", "413", "415"} {
		keys["trans/HTTP_"+status] = true
	}
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	slices.Sort(sorted)
	return sorted
}

func TestProducedKeys(t *testing.T) {
	produced := producedKeys(t)
	listed, err := os.ReadFile(keysFile)
	if want := strings.Join(produced, "\n") + "\n"; err != nil || string(listed) != want {
		if os.Getenv("GLOT_UPDATE") == "" {
			t.Fatalf("%s differs from the keys veto and trans produce; run GLOT_UPDATE=1 go test -run ProducedKeys\n%s", keysFile, want)
		}
		if err := os.WriteFile(keysFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuiltin(t *testing.T) {
	listed, err := os.ReadFile(keysFile)
	if err != nil {
		t.Fatal(err)
	}
	var missing []Missing
	b, err := Load(Options{OnMissing: func(m Missing) { missing = append(missing, m) }})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Check(); err != nil {
		t.Fatal(err)
	}
	messages := make(map[string]map[string]any)
	for key := range strings.FieldsSeq(string(listed)) {
		messages[key] = map[string]any{"count": 2, "min": "1", "max": "9", "values": []string{"a"},
			"index": 0, "type": "x", "field": "f", "message": "m", "other": "o"}
	}
	if len(messages) < 40 {
		t.Fatal("too few keys", len(messages))
	}
	if err := b.Require(messages); err != nil {
		t.Error(err)
	}
}
