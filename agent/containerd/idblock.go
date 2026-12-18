package containerd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/crex"
)

// User and group IDs in a block, the full range of a user namespace.
const blockSize = 65536

// First user and group ID the agent assigns, the first ID of block 1.
//
// The IDs of the operating system are fixed when the machine image is built
// and lie below it, in block 0. The agent assigns every other one.
const firstID = blockSize

// Index of the first block the agent assigns.
const firstBlock = firstID / blockSize

// Index of the last block the agent assigns. The block above it holds
// 4294967295, which the kernel reads as no ID.
const lastBlock = 65534

// IDs a container maps from its ID 0. These are every ID of its block but the
// last, which is the ID of the server of its worker's socket.
const mappedIDs = blockSize - 1

// containerd's form of an ID mapping in a snapshot label, with the first
// container ID, the first host ID, and the number of IDs.
const snapshotMappingFormat = "%d:%d:%d"

// Description of errors from [CheckIDs].
const descCheckIDs = "cannot take the user and group IDs of the agent"

// Directory of the files that give the instance's users and groups.
const etcDir = "/etc"

// Block of [blockSize] user and group IDs, identified by its first ID.
//
// A container maps its IDs 0 to [mappedIDs] - 1 onto the block, in order. The
// server of a worker's socket runs as the block's last ID, which no process
// in the worker's containers can become.
type idBlock uint32

// Returns the user and group ID of the server of the socket of the worker
// that holds b.
func (b idBlock) serverID() uint32 {
	return uint32(b) + mappedIDs
}

// Returns the mapping of a container's IDs onto b.
func (b idBlock) mappings() []specs.LinuxIDMapping {
	return []specs.LinuxIDMapping{
		{ContainerID: 0, HostID: uint32(b), Size: mappedIDs},
	}
}

// Returns the labels that make the overlay snapshotter mount a snapshot with
// a container's IDs mapped onto b, as [idBlock.mappings] maps them.
func (b idBlock) snapshotLabels() map[string]string {
	mapping := fmt.Sprintf(snapshotMappingFormat, 0, uint32(b), mappedIDs)
	return map[string]string{
		snapshots.LabelSnapshotUIDMapping: mapping,
		snapshots.LabelSnapshotGIDMapping: mapping,
	}
}

// Blocks of user and group IDs the agent assigns, from [firstBlock] to
// [lastBlock], each to one worker or to one container of a lease.
//
// Released blocks are assigned again before new ones.
type idBlocks struct {
	mu   sync.Mutex // Protects next and free.
	next uint32     // Index of the lowest block never assigned.
	free []idBlock  // Blocks released, assigned again last released first.
}

// Returns a new pool with every block free.
func newIDBlocks() *idBlocks {
	return &idBlocks{next: firstBlock}
}

// Assigns a free block and returns it.
//
// Fails with [ErrContainer] when every block is assigned.
func (p *idBlocks) take() (idBlock, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.free); n > 0 {
		b := p.free[n-1]
		p.free = p.free[:n-1]
		return b, nil
	}
	if p.next > lastBlock {
		return 0, crex.Fail(ErrContainer).
			Reason("each of the %d blocks of user and group IDs is held by a worker or a container", crex.Safe(lastBlock)).
			Transient().
			Err()
	}
	b := idBlock(p.next * blockSize)
	p.next++
	return b, nil
}

// Frees b, which [idBlocks.take] returned, so it can be assigned again. No
// process may run as any of its IDs.
func (p *idBlocks) release(b idBlock) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free = append(p.free, b)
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
