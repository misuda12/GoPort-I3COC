// genui vypíše texty portu (řetězce v app, ui a game) do res/ui_strings.go pro soubory překladů.
// Spuštění: go generate ./res
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	looksText = regexp.MustCompile(`^[A-Z(][^%\\/_]*[a-z][^%\\/_]*$`)
	skip      = regexp.MustCompile(`omitempty|autoshot|^phase |\.(go|png|dat|json|log|dll|ogg|wav)\b|^[A-Z][a-z]+[A-Z]\w*$|^UI_|^(SE|BGM)\d`)
)

func main() {
	root := os.Args[1]
	set := map[string]bool{}
	for _, dir := range []string{"app", "ui", "game"} {
		files, _ := filepath.Glob(filepath.Join(root, dir, "*.go"))
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") || strings.Contains(file, "autoshot") || strings.Contains(file, "generated") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				panic(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.ImportSpec, *ast.Field:
					return false
				case *ast.BasicLit:
					if n.Kind != token.STRING || n.Value[0] == '`' {
						return true
					}
					s, err := strconv.Unquote(n.Value)
					if err == nil && looksText.MatchString(s) && !skip.MatchString(s) && strings.TrimSpace(s) == s {
						set[s] = true
					}
				}
				return true
			})
		}
	}
	list := make([]string, 0, len(set))
	for s := range set {
		list = append(list, s)
	}
	sort.Strings(list)
	var b strings.Builder
	b.WriteString("// Kód vygenerovaný cmd/genui (go generate ./res). Needitovat ručně.\n\npackage res\n\n")
	b.WriteString("// UIStrings – texty portu pro soubory překladů (klíč „ui“).\nvar UIStrings = []string{\n")
	for _, s := range list {
		fmt.Fprintf(&b, "\t%q,\n", s)
	}
	b.WriteString("}\n")
	if err := os.WriteFile(filepath.Join(root, "res", "ui_strings.go"), []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
}
