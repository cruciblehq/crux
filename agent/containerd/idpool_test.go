package containerd

import (
	"errors"
	"testing"
)

func TestIDPoolAcquire(t *testing.T) {
	p := newIDPool()
	a, errA := p.acquire()
	b, errB := p.acquire()
	if errA != nil || errB != nil {
		t.Fatalf("acquire() = %v, %v", errA, errB)
	}
	if a != firstID || b != firstID+blockSize {
		t.Errorf("acquire() = %d, %d, want %d, %d", a, b, firstID, firstID+blockSize)
	}
}

func TestIDPoolReusesReleased(t *testing.T) {
	p := newIDPool()
	a, _ := p.acquire()
	_, _ = p.acquire()
	p.release(a)
	if got, _ := p.acquire(); got != a {
		t.Errorf("acquire() after release = %d, want %d", got, a)
	}
	if got, _ := p.acquire(); got != firstID+2*blockSize {
		t.Errorf("acquire() = %d, want %d", got, firstID+2*blockSize)
	}
}

func TestIDPoolExhausted(t *testing.T) {
	p := &idPool{next: lastBlock}
	last, err := p.acquire()
	if err != nil {
		t.Fatalf("acquire() = %v", err)
	}
	if uint64(last)+blockSize-1 >= 1<<32-1 {
		t.Errorf("last block ends at %d, want below 4294967295", uint64(last)+blockSize-1)
	}
	if _, err := p.acquire(); !errors.Is(err, ErrContainer) {
		t.Errorf("acquire() = %v, want %v", err, ErrContainer)
	}
}
