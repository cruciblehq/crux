//go:build darwin || linux

package lima

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xexec"
)

// Lima configuration.
const (
	limaVersion      = "2.0.3"   // Lima version to use for the crux VM.
	limaInstanceName = "crux"    // Lima instance name used for the crux VM.
	limaBinDir       = "bin"     // Subdirectory of the Lima installation holding executables.
	limactlName      = "limactl" // Lima command line binary.

	// Directory commands start in inside the VM. Without it, limactl shell
	// tries the host's current directory, which does not exist in the guest.
	guestWorkdir = "/"
)

// Returns the path to the vendored limactl binary.
func (v *VM) limactlBin() string {
	return filepath.Join(v.dir, limaBinDir, limactlName)
}

// Download URL template for Lima releases. Uses placeholders for version,
// OS, and architecture.
const limaDownloadURL = "https://github.com/lima-vm/lima/releases/download/v%s/lima-%s-%s-%s.tar.gz"

// OS names used in Lima release asset URLs.
const (
	limaOSDarwin = "Darwin" // macOS release asset name.
	limaOSLinux  = "Linux"  // Linux release asset name.
)

// Go GOARCH values.
const (
	goarchARM64 = "arm64" // 64-bit ARM.
	goarchAMD64 = "amd64" // 64-bit x86.
)

// Go GOOS values.
const (
	goosDarwin = "darwin" // macOS.
	goosLinux  = "linux"  // Linux.
)

// Architecture identifiers used in Lima YAML configuration.
const (
	limaArchARM64 = "aarch64" // ARM64 (Lima uses aarch64).
	limaArchAMD64 = "x86_64"  // AMD64 (Lima uses x86_64).
)

// State strings that limactl list reports in its Status field.
const (
	limaStateRunning = "Running" // Lima instance is running.
	limaStateStopped = "Stopped" // Lima instance is stopped.
)

// Shared recovery guidance for local Lima command failures.
const recoveryRestartLocalEnvironment = "Restart the local environment and try again."

// OS name used in Lima release asset URLs (e.g. "Darwin", "Linux").
func limaOS() string {
	switch runtime.GOOS {
	case goosDarwin:
		return limaOSDarwin
	case goosLinux:
		return limaOSLinux
	default:
		return runtime.GOOS
	}
}

// Lima architecture identifier for the VM YAML configuration.
func limaArch() string {
	switch runtime.GOARCH {
	case goarchARM64:
		return limaArchARM64
	case goarchAMD64:
		return limaArchAMD64
	default:
		return limaArchAMD64
	}
}

// Architecture identifier for release asset URLs.
//
// Darwin and Linux use different names for the ARM64 architecture in release
// tarballs: Darwin uses "arm64" while Linux uses "aarch64". AMD64 is "x86_64"
// on both.
func limaDownloadArch() string {
	switch runtime.GOARCH {
	case goarchARM64:
		if runtime.GOOS == goosLinux {
			return limaArchARM64 // "aarch64" on Linux
		}
		return goarchARM64 // "arm64" on Darwin
	default:
		return limaArchAMD64 // "x86_64"
	}
}

// Builds the download URL for the appropriate Lima release based on the host
// OS and architecture.
//
// Lima release asset names include the OS and architecture, which are derived
// from the host runtime. For example, on an AMD64 Linux host, this returns the
// URL for the "lima-2.0.3-Linux-x86_64.tar.gz" release asset.
func limaURL() string {
	return fmt.Sprintf(limaDownloadURL, limaVersion, limaVersion, limaOS(), limaDownloadArch())
}

// Ensures the limactl binary is available.
//
// Checks whether limactl is already present in the expected location. If not,
// it downloads the release tarball for the host OS and architecture, extracts
// it, and verifies the limactl binary is present.
func (v *VM) ensureLima(ctx context.Context) error {
	if _, err := os.Stat(v.limactlBin()); err == nil {
		return nil
	}

	slog.InfoContext(ctx, "Lima not found, downloading...",
		"version", limaVersion,
		"arch", limaDownloadArch(),
	)
	body, err := downloadLima(ctx)
	if err != nil {
		return err
	}
	defer body.Close()

	slog.DebugContext(ctx, "Lima downloaded",
		"version", limaVersion,
	)
	return extractLima(body, v.dir)
}

// Requests the Lima release for the host OS and architecture, and returns the
// answer's body, which the caller must close.
func downloadLima(ctx context.Context) (io.ReadCloser, error) {
	const description = "failed to download Lima"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, limaURL(), nil)
	if err != nil {
		return nil, crex.From(err).
			Description(description).
			Reason("the download address of Lima is not valid").
			Blame(crex.BlameDeveloper).
			Err()
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description(description).
			Recovery("Check your network connection, then try again.").
			Err()
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, crex.Fail(nil).
			Description(description).
			Reason("the download server answered %s with HTTP status %d", limaURL(), crex.Safe(resp.StatusCode)).
			Blame(crex.BlameSystem).
			Err()
	}
	return resp.Body, nil
}

// Extracts the Lima distribution from a gzipped tar archive.
//
// All entries are extracted into the destination directory, preserving the
// archive's internal structure and executable permissions. This includes the
// limactl binary and supporting files like guest agents. Any earlier install
// at dest is replaced, and the new install appears only once extraction has
// fully succeeded, so an interrupted download never leaves a partial install.
func extractLima(r io.Reader, dest string) error {
	const description = "failed to install Lima"
	if err := os.RemoveAll(dest); err != nil {
		return crex.From(crex.Explain(err)).
			Description(description).
			Reason("the previous Lima install could not be removed").
			Err()
	}
	if err := archive.Extract(r, dest, archive.Gzip); err != nil {
		return crex.From(err).
			Description(description).
			Err()
	}

	if _, err := os.Stat(filepath.Join(dest, limaBinDir, limactlName)); err != nil {
		return crex.From(crex.Explain(err)).
			Description(description).
			Reason("the Lima archive holds no limactl").
			Err()
	}
	return nil
}

// Executes a command inside the VM.
//
// Blocks until the command completes or the context is cancelled. The command
// executes as the default Lima user inside the guest. The caller must ensure
// the VM is running before calling this function. A non-zero exit code is
// returned, not reported as an error.
func (v *VM) limaGuestExec(ctx context.Context, stdout, stderr io.Writer, command string, args ...string) (int, error) {
	code, err := xexec.Run(ctx, v.limactl(append([]string{"shell", "--workdir", guestWorkdir, limaInstanceName, command}, args...), nil, stdout, stderr))
	if err != nil {
		return code, crex.From(err).
			Description("failed to execute command in local environment").
			Reason("the command could not be started in the virtual machine").
			Recovery(recoveryRestartLocalEnvironment).
			Err()
	}
	return code, nil
}

// Lists all Lima instances managed by crux.
//
// Runs limactl list to enumerate all instances in v's Lima home. Names are
// returned sorted lexicographically. Returns an empty slice when no instances
// have been created.
func (v *VM) limaList(ctx context.Context) ([]string, error) {
	out, err := xexec.Output(ctx, v.limactl([]string{"list", "--format={{.Name}}"}, nil, nil, nil))
	if err != nil {
		return nil, crex.From(err).
			Description("failed to list local machines").
			Reason("limactl could not list its virtual machines").
			Recovery(recoveryRestartLocalEnvironment).
			Err()
	}
	names := strings.Fields(out)
	sort.Strings(names)
	return names, nil
}

// Executes a limactl subcommand synchronously.
//
// Blocks until the command exits or the context is cancelled. Lima's stderr is
// kept out of the user's terminal and included in the error when the command
// fails.
func (v *VM) limactlExec(ctx context.Context, args ...string) error {
	return xexec.Check(ctx, v.limactl(args, nil, nil, nil))
}

// Executes a limactl subcommand synchronously with TTY disabled.
//
// Some limactl commands (e.g. start) emit interactive output (like progress
// bars) that does not render well when captured. This is a wrapper around
// limactlExec that adds the --tty=false flag to disable interactive output
// for commands where this is an issue.
func (v *VM) limactlExecNoTTY(ctx context.Context, args ...string) error {
	return v.limactlExec(ctx, append([]string{"--tty=false"}, args...)...)
}

// Reads the state string limactl reports for the Lima instance.
//
// Returns the raw string from limactl (e.g. "Running", "Stopped"), or an
// empty string if the instance does not exist.
func (v *VM) limaInstanceState(ctx context.Context) string {
	out, err := xexec.Output(ctx, v.limactl([]string{"list", "--format={{.Status}}", limaInstanceName}, nil, nil, nil))
	if err != nil {
		return ""
	}
	return out
}

// Returns the limactl command for args with the Lima environment.
func (v *VM) limactl(args []string, stdin io.Reader, stdout, stderr io.Writer) xexec.Command {
	slog.Debug("executing limactl", "args", args)
	return xexec.Command{
		Path:   v.limactlBin(),
		Args:   args,
		Env:    v.limaEnv(),
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
}

// Environment for limactl commands.
//
// LIMA_HOME is set to v's Lima home so Lima stores its instance data there
// rather than in ~/.lima. PATH, HOME, USER, and TMPDIR are preserved from the
// current process so that limactl can find system tools and resolve user
// directories.
func (v *VM) limaEnv() []string {
	return append([]string{fmt.Sprintf("LIMA_HOME=%s", v.home)}, xexec.Environ("PATH", "HOME", "USER", "TMPDIR")...)
}
