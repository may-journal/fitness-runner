package main

import (
	"maps"
	"slices"
	"sync"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// findMu guards installedPrograms on the path a GitHub command's checks
// take side by side: programOf and reachesDocument.
var findMu sync.Mutex

// programOf finds check name's program. A local check builds outside
// findMu, so the checks beside it never wait on that build.
func programOf(name string) (checkkit.Program, error) {
	if c, ok := localBins[name]; ok {
		return localProgram(c)
	}
	findMu.Lock()
	defer findMu.Unlock()
	return findCheckBinary(name)
}

// pinList lists pins in name order.
func pinList(pins map[string]string) []distribution.CheckPin {
	list := make([]distribution.CheckPin, 0, len(pins))
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		list = append(list, distribution.CheckPin{Name: name, Pin: pins[name]})
	}
	return list
}

// handshake is a check's describe metadata, and whether its handshake gave
// any.
type handshake struct {
	desc checkkit.Describe
	ok   bool
}

// described holds each handshake reachesDocument asked for, failed ones too.
var described sync.Map

// describedOnce is one check's handshake, which callers side by side share.
type describedOnce struct {
	once sync.Once
	h    handshake
}

// reachesDocument reports whether check name's effective patterns let a body
// at virtual path doc reach it. One whose handshake fails is reached.
func reachesDocument(name, doc string) bool {
	h := describedAs(name)
	return !h.ok || reaches(h.desc, doc)
}

// describedAs is check name's handshake, run once per run. Handshakes of
// different checks run side by side.
func describedAs(name string) handshake {
	entry, _ := described.LoadOrStore(name, &describedOnce{})
	d := entry.(*describedOnce)
	d.once.Do(func() { d.h = handshakeOf(name) })
	return d.h
}

// handshakeOf runs check name's handshake.
func handshakeOf(name string) handshake {
	prog, err := programOf(name)
	if err != nil {
		return handshake{}
	}
	r := describeAll([]string{name}, []checkkit.Program{prog})[0]
	return handshake{desc: r.desc, ok: r.describeErr == ""}
}
