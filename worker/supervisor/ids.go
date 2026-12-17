package supervisor

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/cruciblehq/crux/crex"
)

// First user and group ID the agent assigns.
//
// The IDs of the operating system are fixed when the machine image is built
// and lie below it. The agent assigns every other one, so each user namespace
// can take a block of 65536 IDs later.
const firstID = 65536

// Description of errors from [CheckIDs].
const descCheckIDs = "cannot take the user and group IDs of the agent"

// Directory of the files that give the instance's users and groups.
const etcDir = "/etc"

// User and group IDs the agent assigns to the sockets' servers, from [firstID]
// up, one to each server, which is both its user and its group.
//
// Released IDs are assigned again before new ones, so the IDs in use stay
// below [firstID] plus the most servers that ran at once. The kernel's limit
// on processes bounds that, far below the largest ID.
type idPool struct {
	mu   sync.Mutex // Protects next and free.
	next uint32     // Lowest ID never assigned.
	free []uint32   // IDs released, assigned again last released first.
}

// Returns a new pool with every ID free.
func newIDPool() *idPool {
	return &idPool{next: firstID}
}

// Assigns a free ID and returns it.
func (p *idPool) take() uint32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.free); n > 0 {
		id := p.free[n-1]
		p.free = p.free[:n-1]
		return id
	}
	id := p.next
	p.next++
	return id
}

// Frees id, which [idPool.take] returned, so it can be assigned again.
func (p *idPool) release(id uint32) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free = append(p.free, id)
}

// Checks that no user, group, or subordinate ID range of the instance reaches
// the IDs the agent assigns, from 65536 up.
//
// Reads passwd, group, subuid, and subgid in /etc. A missing file holds no
// IDs. Fails with [ErrIDExists] naming the first entry that reaches them,
// since a process with that ID could act as the server of another worker.
func CheckIDs() error {
	return checkIDs(etcDir)
}

// Checks the files of etc as [CheckIDs] does.
func checkIDs(etc string) error {
	checks := []struct {
		file   string
		fields []int // Fields that hold an ID, counting from 0.
		ranged bool  // Whether the second field is the size of a range that starts at the first.
	}{
		{file: "passwd", fields: []int{2, 3}},
		{file: "group", fields: []int{2}},
		{file: "subuid", fields: []int{1}, ranged: true},
		{file: "subgid", fields: []int{1}, ranged: true},
	}
	for _, c := range checks {
		if err := checkIDFile(filepath.Join(etc, c.file), c.fields, c.ranged); err != nil {
			return err
		}
	}
	return nil
}

// Checks that no entry of the file at path holds, in fields, an ID from
// [firstID] up. When ranged is set, the field after the first of fields is the
// size of the range of IDs that starts at it.
func checkIDFile(path string, fields []int, ranged bool) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descCheckIDs).
			Reason("%s could not be read", path).
			Err()
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		entry := strings.Split(scanner.Text(), ":")
		for _, i := range fields {
			if reachesAgentIDs(entry, i, ranged) {
				return crex.Fail(ErrIDExists).
					Description(descCheckIDs).
					Reason("%s gives %q IDs from %d up, which the agent assigns", path, entry[0], crex.Safe(firstID)).
					Recovery("Remove the users, groups, and subordinate ID ranges that reach those IDs from the machine image, then start cruxd again.").
					Blame(crex.BlameSystem).
					Err()
			}
		}
	}
	return nil
}

// Whether field i of entry holds an ID from [firstID] up, or, when ranged is
// set, starts a range that reaches one. A field that is missing or not a
// number holds no ID.
func reachesAgentIDs(entry []string, i int, ranged bool) bool {
	if i >= len(entry) {
		return false
	}
	start, err := strconv.ParseUint(entry[i], 10, 32)
	if err != nil {
		return false
	}
	end := start + 1
	if ranged {
		if i+1 >= len(entry) {
			return false
		}
		size, err := strconv.ParseUint(entry[i+1], 10, 32)
		if err != nil {
			return false
		}
		end = start + size
	}
	return end > firstID
}
