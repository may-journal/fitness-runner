package codemodel

import (
	"slices"
	"strings"
)

// Reach is the one node a name in from's code reaches, or nil. Inner.member
// reaches the full name ending with it that sits nearest from; reachBare
// reads a bare name.
func (g *Graph) Reach(from *Node, file, name string) *Node {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		return g.reachBare(scopeOf(from), file, name)
	}
	for i := range len(parts) - 1 {
		tail := strings.Join(parts[i:], ".")
		if keys := g.keysEnding(file, parts[len(parts)-1], tail); len(keys) > 0 {
			return g.exact(file, pick(from, keys, tail))
		}
	}
	return nil
}

// scopeOf lists the parts of from's full name, outermost first, or none.
func scopeOf(from *Node) []string {
	if from == nil {
		return nil
	}
	return strings.Split(from.Decl.Key(), ".")
}

// reachBare is the type a bare name names in scope's types, innermost first,
// or else the exact top-level name. It walks only to a type, since a bare
// member may be a local or, in JS, need `this.`.
func (g *Graph) reachBare(scope []string, file, name string) *Node {
	for n := len(scope); n > 0; n-- {
		key := strings.Join(append(scope[:n:n], name), ".")
		if slices.ContainsFunc(g.named[g.key(file, key)], typeNode) {
			return g.exact(file, key)
		}
	}
	return g.Unique(file, name)
}

// typeNode reports whether n declares a type or an interface.
func typeNode(n *Node) bool { return n.Decl.TypeLike() }

// keysEnding lists the distinct full names of declarations called last, in
// file's language, that are tail or end with it.
func (g *Graph) keysEnding(file, last, tail string) []string {
	var keys []string
	for _, d := range g.declsNamed(file, last) {
		if k := d.Key(); (k == tail || strings.HasSuffix(k, "."+tail)) && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// pick is the one key, else the key under the innermost type holding from,
// with tail itself last. It is "" for a name that stays ambiguous.
func pick(from *Node, keys []string, tail string) string {
	if len(keys) == 1 {
		return keys[0]
	}
	if from == nil {
		return ""
	}
	scope := strings.Split(from.Decl.Key(), ".")
	for n := len(scope); n >= 0; n-- {
		if k := strings.Join(append(scope[:n:n], tail), "."); slices.Contains(keys, k) {
			return k
		}
	}
	return ""
}

// declsNamed lists every declaration called name in file's language. It reads
// the index on the first lookup, so the index must be whole by then.
func (g *Graph) declsNamed(file, name string) []*Decl {
	if g.byName == nil {
		g.byName = map[string][]*Decl{}
		for _, d := range g.x.Decls {
			k := g.key(d.File, d.Name)
			g.byName[k] = append(g.byName[k], d)
		}
	}
	return g.byName[g.key(file, name)]
}
