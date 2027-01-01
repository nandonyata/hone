// Command go-completions indexes the Go standard library for the browser editor.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type listedPackage struct {
	ImportPath string
	Name       string
	Dir        string
	GoFiles    []string
}

type packageIndex struct {
	Path    string            `json:"path"`
	Name    string            `json:"name"`
	Symbols map[string]string `json:"symbols"`
}

func main() {
	list := exec.Command("go", "list", "-json", "std")
	list.Stderr = os.Stderr
	data, err := list.Output()
	if err != nil {
		log.Fatal(err)
	}
	out := bufio.NewWriter(os.Stdout)
	if err := generate(bytes.NewReader(data), out); err != nil {
		log.Fatal(err)
	}
	if err := out.Flush(); err != nil {
		log.Fatal(err)
	}
}

func generate(input io.Reader, output *bufio.Writer) error {
	decoder := json.NewDecoder(input)
	if _, err := output.WriteString("[\n"); err != nil {
		return err
	}
	first := true
	for {
		var pkg listedPackage
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		parts := "/" + pkg.ImportPath + "/"
		if pkg.Name == "main" || pkg.ImportPath == "builtin" ||
			strings.Contains(parts, "/internal/") || strings.Contains(parts, "/vendor/") {
			continue
		}
		symbols, err := collect(pkg)
		if err != nil {
			return err
		}
		if len(symbols) == 0 {
			continue
		}
		if !first {
			if _, err := output.WriteString(",\n"); err != nil {
				return err
			}
		}
		data, err := json.Marshal(packageIndex{Path: pkg.ImportPath, Name: pkg.Name, Symbols: symbols})
		if err != nil {
			return err
		}
		if _, err := output.Write(data); err != nil {
			return err
		}
		first = false
	}
	_, err := output.WriteString("\n]\n")
	return err
}

func collect(pkg listedPackage) (map[string]string, error) {
	symbols := make(map[string]string)
	add := func(name *ast.Ident, kind string) {
		if name.IsExported() {
			symbols[name.Name] = kind
		}
	}
	for _, filename := range pkg.GoFiles {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, filename), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if decl.Recv == nil {
					add(decl.Name, "function")
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(spec.Name, "type")
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							add(name, decl.Tok.String())
						}
					}
				}
			}
		}
	}
	return symbols, nil
}
