package findings

import "slices"

// The marks a line gets from the line diff of a file before and after --fix.
const (
	kept    = ""
	deleted = "deleted"
	edited  = "edited"
)

// marks compares a, the lines before --fix, with b, the lines after, and
// marks each line of both. In a run of changes, a's lines pair with b's as
// edited, and a's extra lines read deleted while b's read edited.
func marks(a, b []string) (before, after []string) {
	before, after = make([]string, len(a)), make([]string, len(b))
	x, y := 0, 0
	for _, m := range append(matches(a, b), [2]int{len(a), len(b)}) {
		paired := min(m[0]-x, m[1]-y)
		for i := x; i < m[0]; i++ {
			before[i] = deleted
			if i-x < paired {
				before[i] = edited
			}
		}
		for j := y; j < m[1]; j++ {
			after[j] = edited
		}
		x, y = m[0]+1, m[1]+1
	}
	return before, after
}

// maxEdits bounds the edits the diff searches. Past it every line reads
// changed, which keeps a fix that rewrites a huge file quick and small.
const maxEdits = 2000

// search is one run of Myers' O(ND) diff from a to b. The module keeps no
// dependencies, so its few lines live here.
type search struct {
	a, b []string
	// offset shifts a diagonal k to its index in v.
	offset int
	// v holds the furthest x each diagonal reaches. trace[d] holds the
	// diagonals -d-1 through d+1 of v as round d began.
	v     []int
	trace [][]int
}

// matches returns the pairs of equal lines a shortest edit script from a to b
// keeps, in order, or none past maxEdits.
func matches(a, b []string) [][2]int {
	s := search{a: a, b: b, offset: len(a) + len(b) + 1}
	s.v = make([]int, 2*s.offset+1)
	for d := 0; d <= maxEdits; d++ {
		s.trace = append(s.trace, slices.Clone(s.v[s.offset-d-1:s.offset+d+2]))
		if s.round(d) {
			return s.backtrack()
		}
	}
	return nil
}

// round extends every diagonal d edits reach, and reports whether one
// reached the end of both files.
func (s *search) round(d int) bool {
	for k := -d; k <= d; k += 2 {
		if s.reach(d, k) {
			return true
		}
	}
	return false
}

// reach moves along diagonal k after d edits, then follows equal lines.
func (s *search) reach(d, k int) bool {
	at := func(j int) int { return s.v[s.offset+j] }
	x := at(k-1) + 1
	if down(at, d, k) {
		x = at(k + 1)
	}
	x, y := s.snake(x, x-k)
	s.v[s.offset+k] = x
	return x >= len(s.a) && y >= len(s.b)
}

// snake follows equal lines from x, y.
func (s *search) snake(x, y int) (int, int) {
	for x < len(s.a) && y < len(s.b) && s.a[x] == s.b[y] {
		x, y = x+1, y+1
	}
	return x, y
}

// down reports whether diagonal k is best reached from k+1, by a line of b.
// at gives the furthest x of a diagonal.
func down(at func(int) int, d, k int) bool {
	return k == -d || (k != d && at(k-1) < at(k+1))
}

// backtrack walks the trace back from the end, collecting the equal lines
// each round's snake followed.
func (s *search) backtrack() [][2]int {
	x, y := len(s.a), len(s.b)
	var pairs [][2]int
	for d := len(s.trace) - 1; d > 0; d-- {
		window, round := s.trace[d], d
		at := func(j int) int { return window[j+round+1] }
		k, prev := x-y, x-y-1
		if down(at, d, k) {
			prev = k + 1
		}
		px := at(prev)
		pairs = diagonal(pairs, x, y, px, px-prev)
		x, y = px, px-prev
	}
	pairs = diagonal(pairs, x, y, 0, 0)
	slices.Reverse(pairs)
	return pairs
}

// diagonal adds the equal lines from x, y back to px, py, last first.
func diagonal(pairs [][2]int, x, y, px, py int) [][2]int {
	for x > px && y > py {
		x, y = x-1, y-1
		pairs = append(pairs, [2]int{x, y})
	}
	return pairs
}
