package main

import (
	"cmp"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// scriptGate is the `claudeHook` key of .fitnessrc.json: what the Claude
// Code hook counts as a throwaway script in a Bash call.
type scriptGate struct {
	// Interpreters names the commands, such as python3, that may not run code
	// given inline: by -c, a heredoc, a pipe or `-`.
	Interpreters []string `json:"interpreters"`
	// ScriptsDir is the folder, relative to the repo root, where scripts are
	// checked in. A Bash call may write a script file only there.
	ScriptsDir string `json:"scriptsDir"`
	// DataExtensions are the extensions, such as .md or .json, that a Bash
	// call may write anywhere. Such a file holds data, never a script.
	DataExtensions []string `json:"dataExtensions"`
}

// scriptGateFile is the part of .fitnessrc.json the script gate reads.
type scriptGateFile struct {
	// ClaudeHook holds what the Claude Code hook counts as a throwaway script.
	ClaudeHook scriptGate `json:"claudeHook"`
}

// scriptGateSource is this file, whose doc comments describe each key.
//
//go:embed scripts.go
var scriptGateSource []byte

// scriptGateDefaults holds the value each claudeHook key takes when the
// config file leaves it unset.
var scriptGateDefaults = scriptGateFile{ClaudeHook: scriptGate{
	Interpreters: []string{"python", "python3", "node", "nodejs", "deno", "bun", "ruby", "perl", "php",
		"lua", "bash", "sh", "zsh", "dash", "ksh", "fish"},
	ScriptsDir:     "scripts",
	DataExtensions: []string{".md", ".json", ".jsonl", ".txt", ".yml", ".yaml", ".toml", ".csv", ".tsv", ".xml", ".html", ".svg", ".diff", ".patch"},
}}

// scriptGateSection is the claudeHook keys, registered so the schema lists them.
var scriptGateSection = conf.Register[scriptGateFile](scriptGateDefaults, scriptGateSource)

// scriptExtensions are the extensions of a script file, whatever its body.
var scriptExtensions = []string{".sh", ".bash", ".zsh", ".py", ".js", ".mjs", ".cjs", ".ts", ".rb", ".pl", ".php", ".lua"}

// loadScriptGate reads root's claudeHook key, each unset key taking its
// default.
func loadScriptGate(root string) (scriptGate, error) {
	file, err := scriptGateSection.Load(root)
	gate := scriptGateDefaults.ClaudeHook
	if file == nil {
		return gate, err
	}
	set := file.ClaudeHook
	gate.Interpreters = orList(set.Interpreters, gate.Interpreters)
	gate.ScriptsDir = cmp.Or(set.ScriptsDir, gate.ScriptsDir)
	gate.DataExtensions = orList(set.DataExtensions, gate.DataExtensions)
	return gate, err
}

// orList is set, or fallback when the config leaves set out.
func orList(set, fallback []string) []string {
	if set == nil {
		return fallback
	}
	return set
}

// scriptVerdict denies a Bash call in a fitness repo that runs inline
// code or writes a script outside the scripts folder. A config it cannot
// read leaves the defaults, since a run of the suite reports that config.
func scriptVerdict(in claudeHookInput) hookResult {
	if in.Event != "PreToolUse" || in.Tool != "Bash" {
		return hookResult{}
	}
	root, ok := fitnessRoot(in.Cwd)
	if !ok {
		return hookResult{}
	}
	gate, _ := loadScriptGate(root)
	return blockOf(gateRun{scriptGate: gate, root: root}.judge(in.Input.Command, in.Cwd))
}

// blockOf is the result that blocks with reason, or passes for "".
func blockOf(reason string) hookResult {
	if reason == "" {
		return hookResult{}
	}
	return hookResult{reason: reason, failed: 1, ran: true}
}

// gateRun is the script gate of one repo, as it judges one command.
type gateRun struct {
	scriptGate
	root string
}

// judge is the denial for the first throwaway script in command, or "". A
// cd into another repo judges writes against that repo's scripts folder.
func (g gateRun) judge(command, cwd string) string {
	for _, call := range shellCalls(command) {
		if next := afterCd(call, cwd); next != cwd {
			cwd, g.root = next, repoRoot(next, g.root)
		}
		if reason := g.judgeCall(call, cwd); reason != "" {
			return reason
		}
	}
	return ""
}

// repoRoot is the git root above dir, or fallback outside a repo.
func repoRoot(dir, fallback string) string {
	if root, err := gitx.Repo(dir).Toplevel(); err == nil {
		return root
	}
	return fallback
}

// judgeCall is the denial for one call: a shell's -c script judged in turn,
// inline interpreter code, or a script it writes.
func (g gateRun) judgeCall(call shellCall, cwd string) string {
	words, _ := unwrap(call.words)
	if len(words) == 0 {
		return ""
	}
	if script, ok := shellScript(words); ok {
		return g.judge(script, cwd)
	}
	if how := g.inlineCode(words, call.stdin != nil, fedByXargs(call.words, words)); how != "" {
		return g.denial(fmt.Sprintf("this call feeds %s inline code (%s)", filepath.Base(words[0].text), how), "<name>")
	}
	if path := g.scriptWrite(call, cwd); path != "" {
		return g.denial("this call writes the script "+path+" outside "+g.ScriptsDir+"/", filepath.Base(path))
	}
	return ""
}

// denial tells Claude why the rule exists and its next step. That step
// saves the script in the scripts folder as name.
func (g gateRun) denial(what, name string) string {
	return "fitness: " + what + ". Inline scripts vanish and nobody can review them. " +
		"Save this as " + g.ScriptsDir + "/" + name + " with a usage comment, commit it, then run it."
}

// interpreter is the configured interpreter word names, or "" for another
// command. A name covers its versions, such as python3.12 for python3.
func (g gateRun) interpreter(word shellWord) string {
	if !word.known {
		return ""
	}
	base := filepath.Base(word.text)
	for _, name := range g.Interpreters {
		if rest, ok := strings.CutPrefix(base, name); ok && versionSuffix.MatchString(rest) {
			return name
		}
	}
	return ""
}

// versionSuffix matches what may follow an interpreter's name: nothing or
// a version.
var versionSuffix = regexp.MustCompile(`^[0-9.]*$`)

// inlineCode says how an interpreter call gets inline code, or "" when it
// runs a file or is no interpreter. Under xargs, fed is true, and the call
// gets its files as operands.
func (g gateRun) inlineCode(words []shellWord, hasStdin, fed bool) string {
	name := g.interpreter(words[0])
	if name == "" {
		return ""
	}
	if how, done := flagsOf(name).scan(name, words[1:]); done || fed {
		return how
	}
	return stdinCode(hasStdin)
}

// fedByXargs reports whether xargs leads words, the call words unwraps to
// command, so xargs adds operands.
func fedByXargs(words, command []shellWord) bool {
	lead := words[:len(words)-len(command)]
	return slices.ContainsFunc(lead, func(w shellWord) bool { return filepath.Base(w.text) == "xargs" })
}

// stdinCode names where a call with no file operand reads its code.
func stdinCode(hasStdin bool) string {
	if hasStdin {
		return "a heredoc or here-string"
	}
	return "stdin, such as a pipe"
}

// scan reads an interpreter's arguments up to its first operand. It says
// how they give inline code, and done once they settle it.
func (f codeFlags) scan(name string, args []shellWord) (how string, done bool) {
	for i := 0; i < len(args); i++ {
		how, skip, done := f.word(name, args[i:])
		if done {
			return how, true
		}
		i += skip
	}
	return "", false
}

// word judges the argument atop args: how it gives inline code, how many
// words its value takes, and whether it settles the call.
func (f codeFlags) word(name string, args []shellWord) (how string, skip int, done bool) {
	w := args[0].text
	switch {
	case w == "-":
		return "`-` reads the code from stdin", 0, true
	case w == "--" || !strings.HasPrefix(w, "-"):
		return operandCode(name, args), 0, true
	case f.prints(args):
		return "", 0, true
	}
	return f.read(w)
}

// prints reports whether args is one flag that prints a version or help
// and runs no code.
func (f codeFlags) prints(args []shellWord) bool {
	return len(args) == 1 && slices.Contains(append([]string{"--version", "--help", "-h"}, f.info...), args[0].text)
}

// operandCode says how a call whose first operand is operands[0] gets inline
// code: deno's eval subcommand, or none for a script file.
func operandCode(name string, operands []shellWord) string {
	if operands[0].text == "--" {
		operands = operands[1:]
	}
	if len(operands) == 0 {
		return "stdin, after --"
	}
	if name == "deno" && operands[0].text == "eval" {
		return "deno eval"
	}
	return ""
}

// codeFlags is how an interpreter family takes inline code: by long flags
// or short letters. The other fields say which flags take a value or run a
// module, as python's -m does, or print a version when alone.
type codeFlags struct {
	long, longArgs, info []string
	// letters give code; args take the rest of the cluster or the next word,
	// and attached take only the rest of the cluster.
	letters, args, attached, modules string
}

// nodeLong are node's and bun's long flags that give code or take a value.
var nodeLong, nodeLongArgs = []string{"--eval", "--print"}, []string{"--require", "--import", "--loader", "--conditions", "--input-type"}

// families are the code flags by interpreter name. A shell has none: its
// -c runs commands, which the gate judges one by one.
var families = map[string]codeFlags{
	"python": {info: []string{"-V"}, letters: "c", args: "WX", modules: "m"},
	"node":   {long: nodeLong, longArgs: nodeLongArgs, info: []string{"-v"}, letters: "ep", args: "rC"},
	"bun":    {long: nodeLong, longArgs: nodeLongArgs, info: []string{"-v"}, letters: "ep", args: "r"},
	"ruby":   {info: []string{"-v"}, letters: "e", args: "rI"},
	"perl":   {info: []string{"-v"}, letters: "eE", attached: "MmIixFdDC0"},
	"php":    {info: []string{"-v"}, letters: "r", args: "cdz"},
	"lua":    {info: []string{"-v"}, letters: "e", args: "l"},
}

// flagsOf is the code flags of the interpreter name, where python3 and
// nodejs share python's and node's.
func flagsOf(name string) codeFlags {
	switch {
	case strings.HasPrefix(name, "python"):
		return families["python"]
	case name == "nodejs":
		return families["node"]
	}
	return families[name]
}

// read judges one flag word. It says how the flag gives inline code, how
// many words its value takes, and whether it settles the call.
func (f codeFlags) read(w string) (how string, skip int, done bool) {
	if strings.HasPrefix(w, "--") {
		return f.longCode(w)
	}
	for i, c := range w[1:] {
		if how, skip, settled := f.letter(c, i == len(w)-2); settled {
			return how, skip, how != "" || skip < 0
		}
	}
	return "", 0, false
}

// longCode judges a long flag w: it gives inline code, or takes the next
// word as its value unless w holds one after =.
func (f codeFlags) longCode(w string) (how string, skip int, done bool) {
	name, _, valued := strings.Cut(w, "=")
	switch {
	case slices.Contains(f.long, name):
		return "the " + name + " flag", 0, true
	case slices.Contains(f.longArgs, name) && !valued:
		return "", 1, false
	}
	return "", 0, false
}

// letter judges one letter of a short cluster, the last when last is true.
// It settles the cluster once the letter gives code, runs a module, or
// takes a value; a module run returns skip -1.
func (f codeFlags) letter(c rune, last bool) (how string, skip int, settled bool) {
	switch {
	case strings.ContainsRune(f.letters, c):
		return "the -" + string(c) + " flag", 0, true
	case strings.ContainsRune(f.modules, c):
		return "", -1, true
	case strings.ContainsRune(f.args, c) && last:
		return "", 1, true
	}
	return "", 0, strings.ContainsRune(f.args+f.attached, c)
}

// scriptWrite is the script a call writes outside the scripts folder, or "".
func (g gateRun) scriptWrite(call shellCall, cwd string) string {
	for _, target := range writeTargets(call.words) {
		if g.isScript(target, call.stdin) && !g.inScripts(target, cwd) {
			return target.text
		}
	}
	return ""
}

// isScript reports whether a file written with stdin is a script, by its
// extension or by a #! line atop its heredoc, unless its extension is data.
func (g gateRun) isScript(target shellWord, stdin *shellWord) bool {
	ext := strings.ToLower(filepath.Ext(target.text))
	if slices.Contains(g.DataExtensions, ext) {
		return false
	}
	return slices.Contains(scriptExtensions, ext) || stdin != nil && strings.HasPrefix(stdin.text, "#!")
}

// inScripts reports whether target lies in the repo's scripts folder. A
// path the shell expands lies there when it names that folder.
func (g gateRun) inScripts(target shellWord, cwd string) bool {
	if !target.known {
		return strings.Contains("/"+target.text, "/"+g.ScriptsDir+"/")
	}
	path := target.text
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	rel, err := filepath.Rel(realAncestor(filepath.Join(g.root, g.ScriptsDir)), realAncestor(path))
	return err == nil && !escapesRoot(rel)
}

// realAncestor is path with its nearest existing folder's symlinks
// resolved, so a file not written yet compares with its repo's real path.
func realAncestor(path string) string {
	dir, rest := filepath.Clean(path), ""
	for {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return path
		}
		dir, rest = parent, filepath.Join(filepath.Base(dir), rest)
	}
}

// redirectWord matches a word that redirects stdout to a file, capturing the
// file when the word holds it, as in >out.py or 1>>out.py.
var redirectWord = regexp.MustCompile(`^[0-9]?>>?\|?(.*)$`)

// writeTargets are the files a call's words write: each redirect's file and
// each file tee writes.
func writeTargets(words []shellWord) []shellWord {
	out := append(redirectTargets(words), teeTargets(words)...)
	return slices.DeleteFunc(out, func(w shellWord) bool { return strings.HasPrefix(w.text, "&") || w.text == "/dev/null" })
}

// redirectTargets are the files the redirects among words write.
func redirectTargets(words []shellWord) []shellWord {
	var out []shellWord
	for i := 0; i < len(words); i++ {
		target, width := redirectAt(words[i:])
		if width > 0 {
			out = append(out, target)
		}
		i += max(width-1, 0)
	}
	return out
}

// redirectAt reads a redirect atop words: its file, and how many words it
// takes, or 0 for no redirect.
func redirectAt(words []shellWord) (shellWord, int) {
	m := operator(words[0])
	switch {
	case m == nil:
		return shellWord{}, 0
	case m[1] != "":
		return shellWord{text: m[1], known: true}, 1
	case len(words) > 1:
		return words[1], 2
	}
	return shellWord{}, 0
}

// operator is word's redirectWord match when the shell reads it as a
// redirect: known, and not opened by a quote. It is nil for any other word.
func operator(word shellWord) []string {
	if !word.known || word.quoted {
		return nil
	}
	return redirectWord.FindStringSubmatch(word.text)
}

// teeTargets are the files a tee call writes.
func teeTargets(words []shellWord) []shellWord {
	if len(words) == 0 || !words[0].known || filepath.Base(words[0].text) != "tee" {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(words[1:]), func(w shellWord) bool { return strings.HasPrefix(w.text, "-") })
}
