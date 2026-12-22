// Package comments reads the comment blocks of source files, so every check
// reads them the same way.
//
// # Shared views
//
// A run of several checks reads each file once and shares two views of it in
// the folder ViewsEnv names. The code view blanks each comment to spaces, so
// lines and columns stay put. It keeps the directives a tool reads there. The
// comment view holds each block as prose, beside the code it describes.
//
// Code checks read the first through CodeFile, so commented-out code never
// counts. Prose checks read the second through Judge. A view counts only while
// its file keeps its time, and a check run alone builds its own.
//
// A check that hands a whole file to a compiler or formatter uses neither.
package comments

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode"
)

// Opening is the package comment of src, up to its first heading.
func Opening(src []byte) string {
	parsed, ok := parseGo(src)
	if !ok {
		return ""
	}
	opening, _, _ := strings.Cut("\n"+parsed.file.Doc.Text(), "\n# ")
	return strings.TrimSpace(opening)
}

// DeclDoc is the comment on src's top-level function, constant or variable
// name, without the name it opens with, or "" for none.
func DeclDoc(src []byte, name string) string {
	parsed, ok := parseGo(src)
	if !ok {
		return ""
	}
	for _, decl := range parsed.file.Decls {
		if named, group := declared(decl); named == name {
			return Unnamed(name, strings.TrimSpace(group.Text()))
		}
	}
	return ""
}

// declared is the function, or the first constant or variable, that decl
// declares, and its comment.
func declared(decl ast.Decl) (string, *ast.CommentGroup) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name, d.Doc
	case *ast.GenDecl:
		if spec, ok := d.Specs[0].(*ast.ValueSpec); ok {
			return spec.Names[0].Name, d.Doc
		}
	}
	return "", nil
}

// Unnamed is a declaration's doc comment without the leading name and "is".
func Unnamed(name, doc string) string {
	rest, ok := strings.CutPrefix(doc, name+" ")
	if !ok || rest == "" {
		return doc
	}
	if after, is := strings.CutPrefix(rest, "is "); is && after != "" {
		rest = after
	}
	r := []rune(rest)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// Types maps each type in src, keyed Type, and each struct field, keyed
// Type.Field.Inner, to its doc comment as one line.
func Types(src []byte) (map[string]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	docs := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		addTypes(docs, gen)
	}
	return docs, nil
}

// addTypes records each type in a type declaration, with its fields. A
// lone type's comment may sit on the declaration rather than the spec.
func addTypes(docs map[string]string, gen *ast.GenDecl) {
	for _, s := range gen.Specs {
		spec := s.(*ast.TypeSpec)
		doc := spec.Doc
		if doc == nil {
			doc = gen.Doc
		}
		docs[spec.Name.Name] = oneLine(doc)
		if st, ok := spec.Type.(*ast.StructType); ok {
			addFields(docs, spec.Name.Name, st)
		}
	}
}

// addFields records each named field of st under prefix, then the fields
// of each struct nested in one.
func addFields(docs map[string]string, prefix string, st *ast.StructType) {
	for _, field := range st.Fields.List {
		for _, name := range field.Names {
			key := prefix + "." + name.Name
			docs[key] = text(field)
			if inner, ok := field.Type.(*ast.StructType); ok {
				addFields(docs, key, inner)
			}
		}
	}
}

// text is a field's doc comment, else its line comment, as one line.
func text(field *ast.Field) string {
	group := field.Doc
	if group == nil {
		group = field.Comment
	}
	return oneLine(group)
}

// oneLine is a comment's text with its lines joined.
func oneLine(group *ast.CommentGroup) string {
	return strings.Join(strings.Fields(group.Text()), " ")
}
