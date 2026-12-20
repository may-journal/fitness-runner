package bundling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// copyModule copies every regular file under module into dst, leaving out
// hidden folders and files.
func copyModule(module, dst string) error {
	return filepath.WalkDir(module, func(path string, d fs.DirEntry, err error) error {
		if err != nil || hidden(module, path, d) {
			return skip(err, d)
		}
		rel, _ := filepath.Rel(module, path)
		return copyEntry(path, filepath.Join(dst, rel), d)
	})
}

// hidden reports whether path, below module, starts with a dot.
func hidden(module, path string, d fs.DirEntry) bool {
	return path != module && strings.HasPrefix(d.Name(), ".")
}

// skip is what a walk returns for a hidden entry: err when the walk
// failed, else SkipDir for a folder.
func skip(err error, d fs.DirEntry) error {
	if err != nil || !d.IsDir() {
		return err
	}
	return filepath.SkipDir
}

// copyEntry makes the folder or copies the regular file at path to target.
func copyEntry(path, target string, d fs.DirEntry) error {
	if d.IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if !d.Type().IsRegular() {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}

// replace is one replace directive of go.mod.
type replace struct {
	Old struct{ Path, Version string }
	New struct{ Path, Version string }
}

// absoluteReplaces points each replace directive with a relative path at
// the same folder from the copy.
func absoluteReplaces(ctx context.Context, module, src string) error {
	out, err := goCommand(ctx, module, nil, "mod", "edit", "-json")
	if err != nil {
		return err
	}
	var mod struct{ Replace []replace }
	if err := json.Unmarshal(out, &mod); err != nil {
		return fmt.Errorf("read go.mod: %w", err)
	}
	for _, r := range mod.Replace {
		if err := absoluteReplace(ctx, module, src, r); err != nil {
			return err
		}
	}
	return nil
}

// absoluteReplace rewrites r in the copy at src when it names a relative
// folder.
func absoluteReplace(ctx context.Context, module, src string, r replace) error {
	if r.New.Version != "" || filepath.IsAbs(r.New.Path) {
		return nil
	}
	old := r.Old.Path
	if r.Old.Version != "" {
		old += "@" + r.Old.Version
	}
	target := filepath.Join(module, filepath.FromSlash(r.New.Path))
	_, err := goCommand(ctx, src, nil, "mod", "edit", "-replace="+old+"="+target)
	return err
}

// asPackage turns the program in dir into a package named bundled whose
// Main is the program's main, and drops its tests.
func asPackage(dir string) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	renamed := false
	for _, file := range files {
		found, err := rewriteFile(file)
		if err != nil {
			return err
		}
		renamed = renamed || found
	}
	if !renamed {
		return errors.New("its program declares no func main")
	}
	return nil
}

// rewriteFile removes a test file, and rewrites any other as rewrite does.
func rewriteFile(file string) (bool, error) {
	if strings.HasSuffix(file, "_test.go") {
		return false, os.Remove(file)
	}
	return rewrite(file)
}

// rewrite renames file's package main to bundled and its func main, if any,
// to Main, reporting whether it held func main.
func rewrite(file string) (bool, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	edits, err := renames(fset, f, filepath.Base(file))
	if err != nil {
		return false, err
	}
	return len(edits) > 1, os.WriteFile(file, apply(src, edits), 0o644)
}

// renames are the edits that rename f's package main to bundled and its
// func main to Main.
func renames(fset *token.FileSet, f *ast.File, name string) ([]edit, error) {
	if f.Name.Name != "main" {
		return nil, fmt.Errorf("%s is package %s, not a program", name, f.Name.Name)
	}
	edits := []edit{{fset.Position(f.Name.Pos()).Offset, len("main"), "bundled"}}
	main, err := mainDecl(f, name)
	if main != nil {
		edits = append(edits, edit{fset.Position(main.Pos()).Offset, len("main"), "Main"})
	}
	return edits, err
}

// mainDecl is the name of f's func main, or nil without one. A file that
// declares Main fails, since main takes that name.
func mainDecl(f *ast.File, name string) (*ast.Ident, error) {
	var main *ast.Ident
	for _, fn := range funcs(f) {
		switch fn.Name.Name {
		case "Main":
			return nil, fmt.Errorf("%s declares Main, the name its main takes in a bundle", name)
		case "main":
			main = fn.Name
		}
	}
	return main, nil
}

// funcs lists f's functions that are not methods.
func funcs(f *ast.File) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
			out = append(out, fn)
		}
	}
	return out
}

// edit replaces n bytes at offset with text.
type edit struct {
	offset, n int
	text      string
}

// apply makes edits, given in offset order, to src.
func apply(src []byte, edits []edit) []byte {
	var out bytes.Buffer
	at := 0
	for _, e := range edits {
		out.Write(src[at:e.offset])
		out.WriteString(e.text)
		at = e.offset + e.n
	}
	out.Write(src[at:])
	return out.Bytes()
}
