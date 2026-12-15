package requirements

import (
	"path/filepath"
	"strings"
	"testing"
)

func Test0014_1(t *testing.T) {
	cases{
		{"two outer types that each hold a nested Item with a price member, used plainly inside each and by its full name from the other", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, nil)), nil, "check", "code-relations")
			sees(t, out, code, 1, "Shop.sell -> Shop.Item.price", "Garden.grow -> Garden.Item.price", "Shop.swap -> Garden.Item.price")
			notRelated(t, out, "Shop.sell -> Garden.Item.price", "Garden.grow -> Shop.Item.price", "Shop.swap -> Shop.Item.price")
		}},
		{"a top-level Item beside the nested ones, used from a type that holds none", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"src/Item.java": "package app;\n\nclass Item {\n    static void price() {}\n}\n",
				"src/Main.java": "package app;\n\nclass Main {\n    void run() { Item.price(); }\n}\n",
			}
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, files)), nil, "check", "code-relations")
			sees(t, out, code, 1, "Main.run -> Item.price", "Shop.sell -> Shop.Item.price", "Garden.grow -> Garden.Item.price")
			notRelated(t, out, "Main.run -> Shop.Item.price", "Main.run -> Garden.Item.price", "Shop.sell -> Item.price")
		}},
		{"a bare `new Item()` inside Shop beside a top-level Item, and a bare `Item` and local `price` in a type that holds none", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"src/Item.java": "package app;\n\nclass Item {\n    static void price() {}\n}\n",
				"src/Main.java": "package app;\n\nclass Main {\n    Object run() { int price = 0; return new Item(); }\n}\n",
				"src/Shop.java": "package app;\n\nclass Shop {\n    static class Item {\n        void price() {}\n    }\n\n" +
					"    void sell() { Item.price(); }\n\n    Object make() { return new Item(); }\n\n    void swap() { Garden.Item.price(); }\n}\n",
			}
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, files)), nil, "check", "code-relations")
			sees(t, out, code, 1)
			related(t, out, "Shop.make -> Shop.Item", "Main.run -> Item")
			notRelated(t, out, "Shop.make -> Item", "Main.run -> Shop.Item", "Main.run -> Garden.Item", "Main.run -> Shop.Item.price", "Main.run -> Item.price")
		}},
		{"a bare supertype in a header beside a nested one of its name, and a bare `new Item()` in a Shop two packages declare", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"src/Item.java":  "package app;\n\nclass Item {\n    static void price() {}\n}\n",
				"src/Store.java": "package app;\n\nclass Store extends Item {\n    static class Item {}\n}\n",
				"src/Mall.java":  "package other;\n\nclass Shop {\n    static class Item {}\n}\n",
				"src/Shop.java":  "package app;\n\nclass Shop {\n    static class Item {}\n\n    Object make() { return new Item(); }\n}\n",
			}
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, files)), nil, "check", "code-relations")
			sees(t, out, code, 1)
			related(t, out, "Store -> Item")
			notRelated(t, out, "Store -> Store.Item", "Shop.make -> Item", "Shop.make -> Shop.Item")
		}},
		{"a call to a top-level Item's price, which `price()` and `price(int)` overload", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"src/Item.java": "package app;\n\nclass Item {\n    static void price() {}\n\n    static void price(int off) {}\n}\n",
				"src/Main.java": "package app;\n\nclass Main {\n    void run() { Item.price(2); }\n}\n",
			}
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, files)), nil, "check", "code-relations")
			sees(t, out, code, 1)
			related(t, out, "Main.run -> Item.price")
		}},
		{"a call to price on an Item that two packages each declare", func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"src/Item.java":  "package app;\n\nclass Item {\n    static void price() {}\n}\n",
				"src/Other.java": "package other;\n\nclass Item {\n    static void price() {}\n}\n",
				"src/Main.java":  "package app;\n\nclass Main {\n    void run() { Item.price(); }\n}\n",
			}
			out, code := fitness(t, example(t, "happyRepo", relationsCheck(t, files)), nil, "check", "code-relations")
			sees(t, out, code, 1)
			notRelated(t, out, "Main.run -> Item.price")
		}},
	}.run(t)
}

// related fails for each relation the check's output does not name whole.
func related(t *testing.T, out string, relations ...string) {
	t.Helper()
	for _, r := range relations {
		if !strings.Contains(out, r+"\n") && !strings.Contains(out, r+" ") {
			t.Errorf("a use must reach its declaration, want %q:\n%s", r, out)
		}
	}
}

// notRelated fails for each relation the check's output names.
func notRelated(t *testing.T, out string, relations ...string) {
	t.Helper()
	for _, r := range relations {
		if strings.Contains(out, r+"\n") || strings.Contains(out, r+" ") {
			t.Errorf("a member must reach only its own type's member, got %q:\n%s", r, out)
		}
	}
}

// relationsCheck is a repo with two Java types, Shop and Garden, each holding
// a nested Item with a price method, plus files. Its Go check code-relations
// reads the Java code view and fails naming each relation it sees.
func relationsCheck(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	sdk, err := filepath.Abs("..")
	mustDo(t, err)
	repo := map[string]string{
		"src/Shop.java": "package app;\n\nclass Shop {\n    static class Item {\n        void price() {}\n    }\n\n" +
			"    void sell() { Item.price(); }\n\n    void swap() { Garden.Item.price(); }\n}\n",
		"src/Garden.java": "package app;\n\nclass Garden {\n    static class Item {\n        void price() {}\n    }\n\n" +
			"    void grow() { Item.price(); }\n}\n",
		"fitness/go.mod": "module example.com/repo/fitness\n\ngo 1.26\n\nrequire github.com/may-journal/fitness-runner/go v0.0.0\n\n" +
			"replace github.com/may-journal/fitness-runner/go => " + sdk + "\n",
		"fitness/code-relations/README.md": "# Code relations\n\nNames each relation the Java code view sees.\n",
		"fitness/code-relations/main.go": "// Package main names each relation the Java code view sees.\npackage main\n\n" +
			"import (\n\t\"os\"\n\t\"path/filepath\"\n\t\"strings\"\n\n" +
			"\t\"github.com/may-journal/fitness-runner/go/check\"\n\t\"github.com/may-journal/fitness-runner/go/pkg/codemodel\"\n" +
			"\t\"github.com/may-journal/fitness-runner/go/pkg/lang/java/views\"\n)\n\n" +
			"var rule = check.Check{Run: func(ctx *check.Context) (check.Result, error) {\n" +
			"\tvar files []string\n\tentries, _ := os.ReadDir(filepath.Join(ctx.Root, \"src\"))\n\tfor _, e := range entries {\n\t\tfiles = append(files, \"src/\"+e.Name())\n\t}\n" +
			"\tread := func(f string) []string {\n\t\traw, _ := os.ReadFile(filepath.Join(ctx.Root, f))\n\t\treturn strings.Split(string(raw), \"\\n\")\n\t}\n" +
			"\tx := &codemodel.Index{}\n" +
			"\tcode := views.Reader.Read(codemodel.Repo{Files: files, Code: files, Product: files, Read: read}, x)\n" +
			"\tg := codemodel.NewGraph(x, func(string) string { return \"Java\" })\n" +
			"\tfor _, d := range x.Decls {\n\t\tg.Add(d)\n\t}\n\tcode.Relate(g)\n" +
			"\tseen := []string{\"relations seen\"}\n" +
			"\tfor _, o := range g.Seen {\n\t\tseen = append(seen, o.From.Decl.Key()+\" -> \"+o.To.Decl.Key())\n\t}\n" +
			"\treturn check.Fail(len(files), seen...), nil\n}}\n\n" +
			"func main() { check.Main(rule) }\n",
	}
	for name, body := range files {
		repo[name] = body
	}
	return repo
}
