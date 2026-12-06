package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// savedDescribe is one compiled check's handshake answer. It holds the
// file's path and the size, time and inode it had then.
type savedDescribe struct {
	Path     string          `json:"path"`
	Size     int64           `json:"size"`
	Mod      int64           `json:"mod"`
	Inode    uint64          `json:"inode"`
	Protocol int             `json:"protocol"`
	Line     json.RawMessage `json:"describe"`
}

// describeSlot is where one program's handshake is kept, and the stamp of
// its program file now. The answer lives beside a program in a folder
// fitness manages, and in the cache folder for any other.
type describeSlot struct {
	beside, file string
	stamp        savedDescribe
}

// describeOnce answers a compiled check's handshake from the cache while its
// file is unchanged. A script, a changed file or a failed handshake asks the
// program.
func describeOnce(prog checkkit.Program) (d checkkit.Describe, note string, overran bool) {
	slot, ok := slotFor(prog)
	if !ok {
		return describe(prog)
	}
	if saved, ok := slot.answer(); ok {
		return saved, "", false
	}
	line, note, overran := describeLine(prog)
	if note != "" {
		return d, note, overran
	}
	if err := json.Unmarshal(line, &d); err != nil {
		return checkkit.Describe{}, describeFailed + err.Error(), false
	}
	slot.save(line)
	readAnswers.Store(slot.key(), d)
	return d, "", false
}

// slotFor is prog's slot in the cache. ok is false for a script, whose
// answer no build fixes, or a file that cannot be read.
func slotFor(prog checkkit.Program) (slot describeSlot, ok bool) {
	cache, err := distribution.CacheDir()
	if err != nil {
		return slot, false
	}
	info, err := os.Stat(prog.Path)
	if err != nil {
		return slot, false
	}
	sum := sha256.Sum256([]byte(prog.Path + "\x00" + prog.Name))
	slot.file = filepath.Join(cache, distribution.DescribesFolder, hex.EncodeToString(sum[:])+".json")
	if folder := filepath.Dir(prog.Path); ownFolder(folder, cache) {
		slot.beside = filepath.Join(folder, "."+filepath.Base(prog.Path)+"."+hex.EncodeToString(sum[:4])+".describe.json")
	}
	slot.stamp = savedDescribe{Path: prog.Path, Size: info.Size(), Mod: info.ModTime().UnixNano(), Inode: inodeOf(info), Protocol: checkkit.Protocol}
	// Only a compiled check's answer is saved, so a saved answer spares
	// reading the program file.
	if _, saved := slot.answer(); saved {
		return slot, true
	}
	return slot, !scriptOnce(prog.Path, info)
}

// answer returns the handshake saved for the slot's build, reading it once
// per process.
func (s describeSlot) answer() (checkkit.Describe, bool) {
	if saved, ok := readAnswers.Load(s.key()); ok {
		return saved.(checkkit.Describe), true
	}
	saved, ok := s.read()
	if ok {
		readAnswers.Store(s.key(), saved)
	}
	return saved, ok
}

// readAnswers holds each handshake this process read or saved, by its
// slot's key. A hook lists the checks and then runs them, and reads each
// answer once.
var readAnswers sync.Map

// key names the slot's program and the build of it the slot's stamp found.
func (s describeSlot) key() string {
	return fmt.Sprint(s.file, s.stamp.Size, s.stamp.Mod, s.stamp.Inode)
}

// scripts holds whether each program file this process looked at is a
// script, by its path and stamp.
var scripts sync.Map

// scriptOnce reports whether the file at path, as info found it, is a
// script. It reads each build of a file once per process.
func scriptOnce(path string, info os.FileInfo) bool {
	key := fmt.Sprint(path, info.Size(), info.ModTime().UnixNano(), inodeOf(info))
	if script, ok := scripts.Load(key); ok {
		return script.(bool)
	}
	script := isScript(path)
	scripts.Store(key, script)
	return script
}

// ownFolder reports whether fitness manages folder, so it may keep a file
// there: the folder of installed checks, or one inside the cache.
func ownFolder(folder, cache string) bool {
	if configured := os.Getenv(checkkit.ChecksDirEnv); configured != "" {
		if abs, err := filepath.Abs(configured); err == nil && abs == folder {
			return true
		}
	}
	rel, err := filepath.Rel(cache, folder)
	return err == nil && filepath.IsLocal(rel)
}

// read returns the handshake the slot holds, beside the program or in the
// cache, when its stamp matches the program file now.
func (s describeSlot) read() (d checkkit.Describe, ok bool) {
	for _, file := range []string{s.beside, s.file} {
		if d, ok = s.readFrom(file); ok {
			return d, true
		}
	}
	return d, false
}

// readFrom returns the handshake file holds when its stamp matches.
func (s describeSlot) readFrom(file string) (d checkkit.Describe, ok bool) {
	var saved savedDescribe
	raw, err := os.ReadFile(file)
	if file == "" || err != nil || json.Unmarshal(raw, &saved) != nil || !saved.sameFile(s.stamp) {
		return d, false
	}
	err = json.Unmarshal(saved.Line, &d)
	return d, err == nil
}

// sameFile reports whether two stamps name one build of a program under one
// protocol.
func (s savedDescribe) sameFile(other savedDescribe) bool {
	return s.Size == other.Size && s.Mod == other.Mod && s.Inode == other.Inode && s.Protocol == other.Protocol
}

// inodeOf is the inode of the file info describes, which a replaced file
// changes even when its size and time stay.
func inodeOf(info os.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}

// save keeps line, the program's handshake answer, beside the program, or
// in the cache when that folder takes no file. A failed write only costs
// the next run a handshake.
func (s describeSlot) save(line []byte) {
	s.stamp.Line = line
	raw, err := json.Marshal(s.stamp)
	if err != nil || s.beside != "" && replaceFile(s.beside, raw) {
		return
	}
	if os.MkdirAll(filepath.Dir(s.file), 0o700) == nil {
		replaceFile(s.file, raw)
	}
}

// replaceFile writes data to file through a rename and reports whether it
// did. A run beside this one never reads half of it.
func replaceFile(file string, data []byte) bool {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".fitness-write-*")
	if err != nil {
		return false
	}
	_, err = tmp.Write(data)
	if err = cmp.Or(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err == nil
}
