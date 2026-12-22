// cspell:ignore claudesession claudetranscript hookcost prepush

package main

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/may-journal/fitness-runner/go/pkg/comments"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// sources are the files whose doc comments the help commands print, so the
// text has no second copy.
//
//go:embed claudesession.go claudetranscript.go hookcost.go init.go local.go main.go media.go prepush.go review.go status.go
var sources embed.FS

// ownSource is one of sources.
func ownSource(name string) []byte {
	data, err := sources.ReadFile(name)
	if err != nil {
		panic(err) // the embed directive above lacks name
	}
	return data
}

// ownDoc is the comments on a source file's declarations, one paragraph each.
func ownDoc(file string, names ...string) string {
	docs := make([]string, len(names))
	for i, name := range names {
		docs[i] = comments.DeclDoc(ownSource(file), name)
		if docs[i] == "" {
			panic(file + ": " + name + " has no doc comment for `fitness docs` to print")
		}
	}
	return strings.Join(docs, "\n\n")
}

// topics maps each `fitness docs` topic to the comments it prints, whose first
// sentence is its summary.
var topics = map[string]func() string{
	"config": configTopic,
	"github": func() string {
		return strings.Join([]string{
			ownDoc("prepush.go", "checkPlanApproval", "planApprovers"),
			ownDoc("status.go", "runStatus", "publishStatus", "stateClaimed", "statusHeader"),
			ownDoc("media.go", "runMedia", "publishMedia", "mediaPage"),
			ownDoc("review.go", "runReview", "publishReview", "summary"),
		}, "\n\n")
	},
	"hook-cost": func() string {
		return fieldsTopic(checkCost{}, costSummary{})
	},
	"hook-log": func() string {
		return ownDoc("claudesession.go", "hookLogName") + "\n\n" + fieldsTopic(hookLogLine{}, sessionTotal{}, blockFix{})
	},
	"hooks":        func() string { return ownDoc("init.go", "runInit") },
	"local-checks": func() string { return ownDoc("local.go", "loadLocalChecks") },
}

// configTopic is the comment on the config file's type, then on each key.
func configTopic() string {
	schema, err := conf.Schema()
	keys, keysErr := conf.Keys()
	if err != nil || keysErr != nil {
		panic(errors.Join(err, keysErr)) // conf.go compiled, so it also parses
	}
	return schema["description"].(string) + "\n\n" + strings.Join(configLines(keys), "\n")
}

// fieldsTopic is the comment on each entry's type, then on its JSON fields.
func fieldsTopic(entries ...any) string {
	docs := map[string]string{}
	for _, name := range []string{"claudesession.go", "claudetranscript.go", "hookcost.go"} {
		types, err := comments.Types(ownSource(name))
		if err != nil {
			panic(err) // the file compiled, so it also parses
		}
		maps.Copy(docs, types)
	}
	var parts []string
	for _, entry := range entries {
		t := reflect.TypeOf(entry)
		parts = append(parts, comments.Unnamed(t.Name(), docs[t.Name()]), strings.Join(fieldLines(t, docs), "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// fieldLines is one list item per JSON field of struct t, with its comment.
func fieldLines(t reflect.Type, docs map[string]string) []string {
	var lines []string
	for i := range t.NumField() {
		field := t.Field(i)
		if field.Anonymous {
			lines = append(lines, fieldLines(field.Type.Elem(), docs)...)
			continue
		}
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		lines = append(lines, "- `"+key+"`: "+comments.Unnamed(field.Name, docs[t.Name()+"."+field.Name]))
	}
	return lines
}

// firstSentence is the first sentence of a comment, on one line.
func firstSentence(doc string) string {
	first, _, _ := strings.Cut(doc, "\n\n")
	return mdx.Sentences(strings.Join(strings.Fields(first), " "))[0] + "."
}

// runDocs handles `fitness docs [topic]`: with no topic it lists them, and
// with one it prints that topic's doc comments. An unknown topic,
// extra topics, or a flag such as --help exits 2, with the usage or the
// topics.
func runDocs(args []string) int {
	switch {
	case len(args) == 0:
		listTopics(os.Stdout)
		return 0
	case len(args) > 1 || strings.HasPrefix(args[0], "-"):
		fmt.Fprintln(os.Stderr, "fitness docs: name one topic, as `fitness docs [topic]`; `fitness docs` lists them")
		return 2
	}
	return printTopic(args[0])
}

// printTopic prints the named topic, or exits 2 listing the topics when no
// topic has that name.
func printTopic(name string) int {
	if text, ok := topics[name]; ok {
		fmt.Printf("# %s\n\n%s\n", name, text())
		return 0
	}
	fmt.Fprintf(os.Stderr, "fitness docs: no topic named %q; the topics are:\n", name)
	listTopics(os.Stderr)
	return 2
}

// listTopics writes one aligned line per topic: its name and summary.
func listTopics(w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, name := range slices.Sorted(maps.Keys(topics)) {
		fmt.Fprintf(tw, "%s\t%s\n", name, firstSentence(topics[name]()))
	}
	_ = tw.Flush()
}
