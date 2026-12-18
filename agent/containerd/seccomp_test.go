package containerd

import (
	"errors"
	"slices"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/crex"
)

func filterFor(t *testing.T, goarch string) *specs.LinuxSeccomp {
	t.Helper()
	sc, err := ordinarySeccompFilter(goarch)
	if err != nil {
		t.Fatalf("ordinarySeccompFilter(%s) = %v", goarch, err)
	}
	return sc
}

func allowedNames(sc *specs.LinuxSeccomp) []string {
	var names []string
	for _, rule := range sc.Syscalls {
		if rule.Action == specs.ActAllow {
			names = append(names, rule.Names...)
		}
	}
	return names
}

func rulesFor(sc *specs.LinuxSeccomp, name string) []specs.LinuxSyscall {
	var rules []specs.LinuxSyscall
	for _, rule := range sc.Syscalls {
		if slices.Contains(rule.Names, name) {
			rules = append(rules, rule)
		}
	}
	return rules
}

func TestOrdinarySeccompFilterRefusesOtherCalls(t *testing.T) {
	sc := filterFor(t, "arm64")
	if sc.DefaultAction != specs.ActErrno || sc.DefaultErrnoRet == nil || *sc.DefaultErrnoRet != errnoNotImplemented {
		t.Errorf("default = %s %v, want %s %d", sc.DefaultAction, sc.DefaultErrnoRet, specs.ActErrno, errnoNotImplemented)
	}
}

func TestOrdinarySeccompFilterNamesOnlyItsArchitecture(t *testing.T) {
	if got := filterFor(t, "amd64").Architectures; !slices.Equal(got, []specs.Arch{specs.ArchX86_64}) {
		t.Errorf("architectures = %v, want [%s]", got, specs.ArchX86_64)
	}
}

func TestOrdinarySeccompFilterUnknownArchitecture(t *testing.T) {
	_, err := ordinarySeccompFilter("riscv64")
	if !errors.Is(err, ErrContainer) {
		t.Errorf("ordinarySeccompFilter() = %v, want ErrContainer", err)
	}
	if got := crex.BlameOf(err); got != crex.BlameSystem {
		t.Errorf("blame = %s, want %s", got, crex.BlameSystem)
	}
}

func TestOrdinarySeccompFilterAddsArchitectureCalls(t *testing.T) {
	if !slices.Contains(allowedNames(filterFor(t, "amd64")), "arch_prctl") {
		t.Error("amd64 does not allow arch_prctl")
	}
	if slices.Contains(allowedNames(filterFor(t, "arm64")), "arch_prctl") {
		t.Error("arm64 allows arch_prctl, want it refused")
	}
}

func TestOrdinarySeccompFilterRefusesDangerousCalls(t *testing.T) {
	refused := []string{
		"add_key", "bpf", "clone3", "finit_module", "init_module", "io_uring_enter",
		"io_uring_register", "io_uring_setup", "kexec_load", "keyctl", "modify_ldt",
		"mount", "open_by_handle_at", "perf_event_open", "pivot_root",
		"process_vm_readv", "process_vm_writev", "ptrace", "remap_file_pages",
		"request_key", "setns", "umount2", "unshare", "userfaultfd",
	}
	allowed := allowedNames(filterFor(t, "amd64"))
	for _, name := range refused {
		if slices.Contains(allowed, name) {
			t.Errorf("%s is allowed, want it refused", name)
		}
	}
}

func TestOrdinarySeccompFilterCloneWithoutNamespaces(t *testing.T) {
	rules := rulesFor(filterFor(t, "arm64"), "clone")
	if len(rules) != 1 || len(rules[0].Args) != 1 {
		t.Fatalf("clone rules = %+v, want one with one condition", rules)
	}
	arg := rules[0].Args[0]
	if arg.Index != 0 || arg.Value != cloneNamespaceFlags || arg.ValueTwo != 0 || arg.Op != specs.OpMaskedEqual {
		t.Errorf("clone condition = %+v, want the namespace flags masked to 0", arg)
	}
}

func TestOrdinarySeccompFilterSocketFamilies(t *testing.T) {
	var families []uint64
	for _, rule := range rulesFor(filterFor(t, "arm64"), "socket") {
		if rule.Action == specs.ActAllow {
			families = append(families, rule.Args[0].Value)
		}
	}
	slices.Sort(families)
	want := []uint64{familyUnix, familyInet, familyInet6, familyNetlink}
	if !slices.Equal(families, want) {
		t.Errorf("socket families = %v, want %v", families, want)
	}
}

func TestOrdinarySeccompFilterNetlinkRouteOnly(t *testing.T) {
	for _, rule := range rulesFor(filterFor(t, "arm64"), "socket") {
		if rule.Action != specs.ActAllow || rule.Args[0].Value != familyNetlink {
			continue
		}
		if len(rule.Args) != 2 || rule.Args[1].Index != 2 || rule.Args[1].Value != netlinkRoute || rule.Args[1].Op != specs.OpEqualTo {
			t.Errorf("netlink condition = %+v, want protocol %d only", rule.Args, netlinkRoute)
		}
	}
}

func TestOrdinarySeccompFilterOtherNetlinkProtocolsUnsupported(t *testing.T) {
	var refused []specs.LinuxSyscall
	for _, rule := range rulesFor(filterFor(t, "arm64"), "socket") {
		if rule.Action == specs.ActErrno {
			refused = append(refused, rule)
		}
	}
	if len(refused) != 1 {
		t.Fatalf("refusing socket rules = %+v, want one", refused)
	}
	r := refused[0]
	if r.ErrnoRet == nil || *r.ErrnoRet != 93 {
		t.Errorf("errno = %v, want 93 (EPROTONOSUPPORT)", r.ErrnoRet)
	}
	if len(r.Args) != 2 || r.Args[0].Value != familyNetlink || r.Args[1].Index != 2 || r.Args[1].Value != netlinkRoute || r.Args[1].Op != specs.OpNotEqual {
		t.Errorf("conditions = %+v, want netlink with any protocol but %d", r.Args, netlinkRoute)
	}
}

func TestOrdinarySeccompFilterIoctlOnlyOrdinaryRequests(t *testing.T) {
	rules := rulesFor(filterFor(t, "arm64"), "ioctl")
	if len(rules) != len(ordinaryIoctls) {
		t.Fatalf("ioctl rules = %d, want one for each of the %d ordinary requests", len(rules), len(ordinaryIoctls))
	}
	for _, rule := range rules {
		if rule.Action != specs.ActAllow || len(rule.Args) != 1 {
			t.Fatalf("ioctl rule = %+v, want an allow with one condition", rule)
		}
		arg := rule.Args[0]
		if arg.Index != ioctlRequestArg || arg.Op != specs.OpMaskedEqual || arg.Value != ioctlRequestBits || !slices.Contains(ordinaryIoctls, arg.ValueTwo) {
			t.Errorf("ioctl condition = %+v, want the low 32 bits of the request to be an ordinary one", arg)
		}
	}
}

func TestOrdinarySeccompFilterRefusesTerminalInjection(t *testing.T) {
	const tiocsti = 0x5412
	if slices.Contains(ordinaryIoctls, tiocsti) {
		t.Error("TIOCSTI is allowed, want it refused")
	}
}
