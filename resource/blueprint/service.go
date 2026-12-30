package blueprint

import (
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// A service the blueprint uses, with its manifest.
//
// The builder loads each service the blueprint refers to, and keeps its
// manifest beside the entry the plan holds for it, since binding its
// dependencies reads the manifest.
type service struct {
	desc     bundle.Service    // Service as the plan holds it, with frozen reference and ingress.
	resource manifest.Resource // The service manifest's resource.
	cfg      *manifest.Service // The service's manifest.
}
