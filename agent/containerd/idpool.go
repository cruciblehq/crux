package containerd

import (
	"sync"

	"github.com/cruciblehq/crux/crex"
)

// The blocks of user and group IDs the agent assigns, from [firstBlock] to
// [lastBlock], each to one worker or to one container of a lease.
//
// Released blocks are assigned again before new ones.
type idPool struct {
	mu   sync.Mutex // Protects next and free.
	next uint32     // Index of the lowest block never assigned.
	free []idBlock  // Blocks released, assigned again last released first.
}

// Returns a new pool with every block free.
func newIDPool() *idPool {
	return &idPool{next: firstBlock}
}

// Assigns a free block and returns it.
//
// Fails with [ErrContainer] when every block is assigned.
func (p *idPool) acquire() (idBlock, error) {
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

// Frees b, which [idPool.acquire] returned, so it can be assigned again. No
// process may run as any of its IDs.
func (p *idPool) release(b idBlock) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free = append(p.free, b)
}
