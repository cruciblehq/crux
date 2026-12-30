package containerd

import (
	"sync"

	"github.com/cruciblehq/crux/agent/containerd/netns"
)

// Something the instance gives up for the containers that need it.
//
// A relaxation widens what one container may do. A concession widens what the
// instance allows, so the kernel applies it to every container at once. Each
// is held by the containers whose profiles hold it, and lasts while one of
// them exists. The first container to hold it makes the change on the instance,
// and the last to release it takes the change back, so the instance returns to
// its baseline once no container needs it. A concession that the firewall reads
// for each container, rather than one the instance turns on, has nothing to
// enable or disable, and only knows its holders ([concession.heldBy]).
type concession struct {
	mu      sync.Mutex              // Serializes changes to the holders and to the instance.
	holders map[*container]struct{} // Containers that hold the concession.
	enable  func() error            // Makes the change on the instance for the first holder; nil when nothing on the instance changes.
	disable func() error            // Takes the change back after the last holder; nil when nothing on the instance changes.
}

// Returns a concession that no container holds, which enable turns on and
// disable turns off. Either may be nil.
func newConcession(enable, disable func() error) *concession {
	return &concession{
		holders: make(map[*container]struct{}),
		enable:  enable,
		disable: disable,
	}
}

// Returns the concession that lets packets pass through the instance from one
// container to another.
//
// The kernel turns forwarding on for the whole instance, so it applies to
// every container. The firewall still drops every connection that
// [newBoundConnections] does not let through.
func newForwarding() *concession {
	return newConcession(netns.EnableForwarding, netns.DisableForwarding)
}

// Returns the concession that lets the firewall connect a container to the
// endpoints of the services its service is bound to.
//
// A container that holds it also takes the connections to its own service's
// endpoints ([Agent.allowBoundConnections]). Nothing on the instance changes
// when a container holds it. The firewall's rules name each holder's own
// addresses, so they allow nothing to any other container.
func newBoundConnections() *concession {
	return newConcession(nil, nil)
}

// Has the container hold the concession, and makes the change on the instance
// when it is the first holder.
//
// A container that already holds it is left as it is. When the change cannot
// be made, the container does not hold it.
func (s *concession) acquire(c *container) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.holders[c]; ok {
		return nil
	}
	if len(s.holders) == 0 && s.enable != nil {
		if err := s.enable(); err != nil {
			return err
		}
	}
	s.holders[c] = struct{}{}
	return nil
}

// Has the container stop holding the concession, and takes the change on the
// instance back when it was the last holder.
//
// A container that does not hold it is left as it is. The container stops
// holding it even when taking the change back fails, so the next holder
// enables it again.
func (s *concession) release(c *container) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.holders[c]; !ok {
		return nil
	}
	delete(s.holders, c)
	if len(s.holders) == 0 && s.disable != nil {
		return s.disable()
	}
	return nil
}

// Whether the container holds the concession.
func (s *concession) heldBy(c *container) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.holders[c]
	return ok
}
