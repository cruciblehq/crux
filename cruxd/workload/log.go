package workload

import "github.com/cruciblehq/crux/spec/workload"

// Returns the key and value pairs that name the worker id in a log record.
func identityAttrs(id workload.Identity) []any {
	return []any{
		"blueprint", id.Blueprint,
		"service", id.Service,
		"replica", id.Replica,
		"worker", id.Worker,
	}
}
