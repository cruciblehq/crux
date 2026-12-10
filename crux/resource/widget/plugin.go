package widget

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	es "github.com/evanw/esbuild/pkg/api"
)

const (
	pluginName = "crux-internal-es-plugin" // Identifier registered with esbuild for the internal module resolution plugin.

	// Directory where third-party widget dependencies are resolved from
	// during esbuild module resolution.
	dependenciesDirName = "node_modules"

	// File a directory import resolves to.
	directoryIndexFile = "index.js"
)

// Internal esbuild plugin that handles module resolution logic via [resolveModule].
//
// Most dependencies are resolved from the local 'node_modules' directory (or
// whatever is set by dependenciesDirName), except for modules used by the
// Crucible stack, like react, react-reconciler, @cruciblehq/ui, and
// @cruciblehq/ui-web. These are treated as externals to avoid bundling them,
// since Crucible provides them where the widget runs.
var plugin = es.Plugin{
	Name: pluginName,
	Setup: func(build es.PluginBuild) {
		type buildState struct {
			startTime time.Time
		}

		state := &buildState{}

		build.OnStart(func() (es.OnStartResult, error) {
			state.startTime = time.Now()
			slog.Info("build started")
			return es.OnStartResult{}, nil
		})

		build.OnEnd(func(result *es.BuildResult) (es.OnEndResult, error) {
			duration := time.Since(state.startTime)
			slog.Info(fmt.Sprintf("build finished in %s with %d error(s) and %d warning(s)",
				duration, len(result.Errors), len(result.Warnings)))
			return es.OnEndResult{}, nil
		})

		build.OnResolve(es.OnResolveOptions{Filter: ".*"}, func(args es.OnResolveArgs) (es.OnResolveResult, error) {
			slog.Debug(fmt.Sprintf("resolving module '%s' in '%s'", args.Path, args.ResolveDir))
			return resolveModule(*build.InitialOptions, args)
		})
	},
}

// Delegates the resolution logic based on the type of import.
func resolveModule(options es.BuildOptions, args es.OnResolveArgs) (es.OnResolveResult, error) {
	if args.Kind == es.ResolveEntryPoint {
		return resolveEntryPoint(args)
	}
	return resolveImport(options, args)
}

// Handles the resolution of the build's entry point.
func resolveEntryPoint(args es.OnResolveArgs) (es.OnResolveResult, error) {
	return es.OnResolveResult{Path: args.Path}, nil
}

// Handles the resolution of imports.
//
// Modules used by the Crucible stack are treated as externals and not bundled.
// Relative imports are resolved from the importing file, and other imports
// from the local dependencies directory, to their actual file paths. The
// external modules are react, react-reconciler, @cruciblehq/ui, and
// @cruciblehq/ui-web.
func resolveImport(options es.BuildOptions, args es.OnResolveArgs) (es.OnResolveResult, error) {
	if isExternal(options.External, args.Path) {
		return es.OnResolveResult{
			Path:        args.Path,
			External:    true,
			SideEffects: es.SideEffectsFalse,
		}, nil
	}
	return es.OnResolveResult{
		Path:        resolveFile(importPath(options, args)),
		External:    false,
		SideEffects: es.SideEffectsTrue,
	}, nil
}

// Whether path names one of the modules in externals, or a path inside one.
func isExternal(externals []string, path string) bool {
	for _, e := range externals {
		if path == e || strings.HasPrefix(path, fmt.Sprintf("%s/", e)) {
			return true
		}
	}
	return false
}

// Returns the path the import in args names: relative to the importing file
// for a relative import, and in the dependencies directory of the project
// otherwise.
func importPath(options es.BuildOptions, args es.OnResolveArgs) string {
	if strings.HasPrefix(args.Path, "./") || strings.HasPrefix(args.Path, "../") {
		return filepath.Join(args.ResolveDir, args.Path)
	}
	projectRoot := options.AbsWorkingDir
	if projectRoot == "" {
		projectRoot, _ = os.Getwd()
	}
	return filepath.Join(projectRoot, dependenciesDirName, args.Path)
}

// Returns the file an import of path loads: path with ".js" added when path
// does not exist, the index file of the directory at path, or path itself.
func resolveFile(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		jsPath := fmt.Sprintf("%s.js", path)
		if _, err := os.Lstat(jsPath); err == nil {
			return jsPath
		}
		return path
	}
	if info.IsDir() {
		return filepath.Join(path, directoryIndexFile)
	}
	return path
}
