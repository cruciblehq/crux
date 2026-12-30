package companion

import "fmt"

// The domain every name a worker resolves ends in, as a fully qualified name.
//
// Names in it come from the blueprint alone, so the worker's DNS server
// answers them, and never asks anyone else.
const NameDomain = "internal."

// Returns the fully qualified name of one port of a dependency, such as
// "sql.db.internal." for port sql of dependency db.
//
// The dependency is named by its local name, the one the service declares, and
// the port by its name in the dependency's interface. Both always appear, so a
// name keeps its meaning when an interface gains a port.
func PortName(dependency, port string) string {
	return fmt.Sprintf("%s.%s.%s", port, dependency, NameDomain)
}
