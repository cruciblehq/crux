package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/cruciblehq/crux/cgroup"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
)

const (
	clientCommand    = "client"
	companionPackage = "github.com/cruciblehq/crux/cmd/cruxw"
)

// Where there is no go command, such as on an instance, the cruxw program is
// built beforehand and passed with -cruxw.
var companionFlag = flag.String("cruxw", "", "path of the cruxw program; built with the go command when empty")

var (
	buildOnce sync.Once
	buildDir  string
	buildOut  []byte
	buildErr  error
)

func TestMain(m *testing.M) {
	// The socket tests run clients from the test binary, in the cgroups they
	// call from.
	if len(os.Args) > 1 && os.Args[1] == clientCommand {
		os.Exit(runClient(os.Args[2:]))
	}
	flag.Parse()
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func runClient(args []string) int {
	if len(args) != 2 && len(args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: client <socket> <target> [readiness]")
		return 2
	}
	resp, err := clientRequest(unixClient(args[0]), args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	fmt.Println(resp.StatusCode)
	if _, err := io.Copy(os.Stdout, resp.Body); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// Gets the target, the first of args, or puts the readiness body that
// follows it.
func clientRequest(c *http.Client, args []string) (*http.Response, error) {
	url := fmt.Sprintf("http://worker%s", args[0])
	if len(args) == 1 {
		return c.Get(url)
	}
	req, err := http.NewRequest(http.MethodPut, url, strings.NewReader(args[1]))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", companion.MediaTypeReadiness.With(companion.BodyFormat))
	return c.Do(req)
}

func unixClient(socket string) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", socket)
			},
		},
	}
}

func companionProgram(t *testing.T) string {
	t.Helper()
	if *companionFlag != "" {
		return *companionFlag
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("building cruxw takes the go command; pass -cruxw with the path of a cruxw program")
	}
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cruxw")
		if buildErr == nil {
			buildOut, buildErr = exec.Command(goTool, "build", "-o", buildDir, companionPackage).CombinedOutput()
		}
	})
	if buildErr != nil {
		t.Fatalf("go build %s: %v\n%s", companionPackage, buildErr, buildOut)
	}
	return filepath.Join(buildDir, "cruxw")
}

func workerCgroup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("companions run only on Linux")
	}
	if os.Geteuid() != 0 {
		t.Skip("a companion runs in a cgroup of its own, and creating one takes root")
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, "cgroup.controllers")); err != nil {
		t.Skip("no cgroup v2 hierarchy is mounted")
	}
	base := fmt.Sprintf("/socket-test-%s", rand.Text())
	t.Cleanup(func() {
		if err := cgroup.Delete(base); err != nil {
			t.Error(err)
		}
	})
	return path.Join(base, "worker")
}

func openTestSocket(t *testing.T, cgroupPath string) *Socket {
	t.Helper()
	sock, _ := openJournaledSocket(t, cgroupPath)
	return sock
}

func openJournaledSocket(t *testing.T, cgroupPath string) (*Socket, <-chan []byte) {
	t.Helper()
	o, entries := newConnectorWithJournal(t, companionProgram(t))
	sock, err := o.Open(testBlueprint, testReplica, testWorker, cgroupPath, testCompanionID, ignoreReport)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sock.Close(); err != nil {
			t.Error(err)
		}
	})
	return sock, entries
}

func logged(entries <-chan []byte) string {
	var b strings.Builder
	for {
		select {
		case e := <-entries:
			b.Write(e)
			b.WriteString("\n")
		default:
			return b.String()
		}
	}
}

func socketPath(sock *Socket) string {
	return filepath.Join(sock.dir, companion.SocketName)
}

func checkError(t *testing.T, resp *http.Response, code companion.ErrorCode) {
	t.Helper()
	if resp.StatusCode != code.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, code.HTTPStatus())
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var e companion.Error
	if err := codec.Decode(data, &e, companion.BodyFormat); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if e.Code != code {
		t.Errorf("code = %q, want %q", e.Code, code)
	}
}

func callFrom(t *testing.T, sock *Socket, cgroupPath string, args ...string) (int, []byte) {
	t.Helper()
	if err := cgroup.Create(cgroupPath); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := exec.Command("/proc/self/exe", append([]string{clientCommand, socketPath(sock)}, args...)...)
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cgroup.Start(cmd, cgroupPath); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	status, body, _ := strings.Cut(out.String(), "\n")
	code, err := strconv.Atoi(status)
	if err != nil {
		t.Fatal(err)
	}
	return code, []byte(body)
}

func TestSocketAnswersWorker(t *testing.T) {
	cg := workerCgroup(t)
	sock, entries := openJournaledSocket(t, cg)
	code, body := callFrom(t, sock, path.Join(cg, "container"), companion.IdentityPath())
	if code != http.StatusOK {
		t.Fatalf("status = %d, want %d; cruxw logged:\n%s", code, http.StatusOK, logged(entries))
	}
	var got companion.WorkerIdentity
	if err := codec.Decode(body, &got, companion.BodyFormat); err != nil {
		t.Fatal(err)
	}
	if got != testIdentity() {
		t.Errorf("identity = %+v, want %+v", got, testIdentity())
	}
}

func TestSocketRefusesOtherProcess(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	resp, err := unixClient(socketPath(sock)).Get(fmt.Sprintf("http://worker%s", companion.IdentityPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	checkError(t, resp, companion.ErrorCodeWorkerNotIdentified)
}

func TestSocketRefusesCompanionCgroup(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	if code, _ := callFrom(t, sock, sock.companionCgroup, companion.IdentityPath()); code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", code, http.StatusForbidden)
	}
}

func TestSocketCompanionCgroup(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", sock.process.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), fmt.Sprintf("0::%s", control.CompanionCgroup(cg)); got != want {
		t.Errorf("cgroup = %q, want %q", got, want)
	}
}

func TestSocketCompanionUser(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", sock.process.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatUint(uint64(sock.id), 10)
	for _, line := range strings.Split(string(data), "\n") {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "Uid", "Gid":
			if fields := strings.Fields(value); len(fields) != 4 || fields[0] != id || fields[1] != id || fields[2] != id || fields[3] != id {
				t.Errorf("%s = %q, want %s four times", key, value, id)
			}
		case "Groups", "CapEff", "CapPrm":
			if v := strings.TrimSpace(value); v != "" && strings.Trim(v, "0") != "" {
				t.Errorf("%s = %q, want none", key, v)
			}
		}
	}
}

func TestSocketCompanionNamespaces(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	for _, ns := range []string{"net", "ipc"} {
		theirs, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/%s", sock.process.cmd.Process.Pid, ns))
		if err != nil {
			t.Fatal(err)
		}
		ours, err := os.Readlink(fmt.Sprintf("/proc/self/ns/%s", ns))
		if err != nil {
			t.Fatal(err)
		}
		if theirs == ours {
			t.Errorf("%s namespace = %s, want one of its own", ns, theirs)
		}
	}
}

func TestSocketPassesOnReadiness(t *testing.T) {
	cg := workerCgroup(t)
	o, entries := newConnectorWithJournal(t, companionProgram(t))
	reports := make(chan control.Report, 1)
	sock, err := o.Open(testBlueprint, testReplica, testWorker, cg, testCompanionID, func(r control.Report) {
		reports <- r
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	container := path.Join(cg, "container")
	code, _ := callFrom(t, sock, container, companion.ReadinessPath(), `{"state":"ready"}`)
	if code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; cruxw logged:\n%s", code, http.StatusNoContent, logged(entries))
	}
	r := <-reports
	if r.Cgroup != container || r.Readiness.State != companion.WorkerReadinessReady {
		t.Errorf("report = %+v, want ready from %s", r, container)
	}
}

func TestSocketCompanionLogsToJournal(t *testing.T) {
	cg := workerCgroup(t)
	o, entries := newConnectorWithJournal(t, companionProgram(t))
	sock, err := o.Open(testBlueprint, testReplica, testWorker, cg, testCompanionID, ignoreReport)
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	entry := string(<-entries)
	if !strings.Contains(entry, "SYSLOG_IDENTIFIER=cruxw\n") {
		t.Errorf("entry = %q, want one of cruxw", entry)
	}
}

func startLeftover(t *testing.T, cgroupPath string) *exec.Cmd {
	t.Helper()
	if err := cgroup.Create(cgroupPath); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "600")
	if err := cgroup.Start(cmd, cgroupPath); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestSocketOpenKillsLeftovers(t *testing.T) {
	cg := workerCgroup(t)
	leftover := startLeftover(t, control.CompanionCgroup(cg))
	openTestSocket(t, cg)
	if err := leftover.Wait(); err == nil {
		t.Error("Wait() = nil, want the leftover killed")
	}
}

func TestSocketRestartKillsLeftovers(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	leftover := startLeftover(t, sock.companionCgroup)
	if err := sock.process.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := leftover.Wait(); err == nil {
		t.Error("Wait() = nil, want the leftover killed")
	}
}

func TestSocketMount(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	m := sock.Mount()
	if m.Destination != companion.SocketDir || m.Source != sock.dir {
		t.Errorf("Mount() = %+v, want %s mounted at %s", m, sock.dir, companion.SocketDir)
	}
}

func TestSocketCloseRemovesDirAndCgroup(t *testing.T) {
	cg := workerCgroup(t)
	sock, err := newConnector(t, companionProgram(t)).Open(testBlueprint, testReplica, testWorker, cg, testCompanionID, ignoreReport)
	if err != nil {
		t.Fatal(err)
	}
	if err := sock.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(dir) = %v, want %v", err, os.ErrNotExist)
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, sock.companionCgroup)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(cgroup) = %v, want %v", err, os.ErrNotExist)
	}
}

func TestSocketRestartsCompanion(t *testing.T) {
	cg := workerCgroup(t)
	sock := openTestSocket(t, cg)
	data, err := os.ReadFile(filepath.Join(cgroup.Root, sock.companionCgroup, "cgroup.procs"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Kill(); err != nil {
		t.Fatal(err)
	}
	// The connection waits in the kernel until the companion started again accepts it.
	if code, _ := callFrom(t, sock, path.Join(cg, "container"), companion.IdentityPath()); code != http.StatusOK {
		t.Errorf("status = %d, want %d", code, http.StatusOK)
	}
}

var testNameAddr = netip.MustParseAddr("fd00::1")

func serveTestNames(t *testing.T, sock *Socket) net.Addr {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ln, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	packet, err := conn.File()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := ln.File()
	if err != nil {
		t.Fatal(err)
	}
	names := control.Names{
		Addresses: map[string]netip.Addr{
			"sql.db.internal.": testNameAddr,
		},
	}
	if err := sock.ServeNames(context.Background(), names, packet, stream); err != nil {
		t.Fatalf("ServeNames() = %v", err)
	}
	return conn.LocalAddr()
}

func resolve(t *testing.T, server net.Addr) netip.Addr {
	t.Helper()
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 1})
	if err := b.StartQuestions(); err != nil {
		t.Fatal(err)
	}
	err := b.Question(dnsmessage.Question{
		Name:  dnsmessage.MustNewName("sql.db.internal."),
		Type:  dnsmessage.TypeAAAA,
		Class: dnsmessage.ClassINET,
	})
	if err != nil {
		t.Fatal(err)
	}
	query, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("udp", server.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// The socket is bound already, so the query waits in it until a companion reads.
	if _, err := conn.Write(query); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read() = %v, want an answer", err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(buf[:n]); err != nil {
		t.Fatal(err)
	}
	if len(m.Answers) != 1 {
		t.Fatalf("answers = %d, want 1", len(m.Answers))
	}
	aaaa, ok := m.Answers[0].Body.(*dnsmessage.AAAAResource)
	if !ok {
		t.Fatalf("answer = %T, want an AAAA record", m.Answers[0].Body)
	}
	return netip.AddrFrom16(aaaa.AAAA)
}

func TestSocketServeNames(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	if got := resolve(t, serveTestNames(t, sock)); got != testNameAddr {
		t.Errorf("address = %s, want %s", got, testNameAddr)
	}
}

func TestSocketServeNamesAfterRestart(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	server := serveTestNames(t, sock)
	sock.mu.Lock()
	p := sock.process
	sock.mu.Unlock()
	if err := p.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// Only a companion started after this one exited can answer.
	<-p.exited
	if got := resolve(t, server); got != testNameAddr {
		t.Errorf("address = %s, want %s", got, testNameAddr)
	}
}

func TestSocketServeNames_Invalid(t *testing.T) {
	sock := openTestSocket(t, workerCgroup(t))
	packet, stream, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	names := control.Names{
		Addresses: map[string]netip.Addr{
			"example.com.": testNameAddr,
		},
	}
	if err := sock.ServeNames(context.Background(), names, packet, stream); !errors.Is(err, control.ErrInvalidNames) {
		t.Errorf("ServeNames() = %v, want %v", err, control.ErrInvalidNames)
	}
	if err := packet.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Close() = %v, want the file closed already", err)
	}
}

func TestSocketMissingProgram(t *testing.T) {
	cg := workerCgroup(t)
	_, err := newConnector(t, "/nonexistent/cruxw").Open(testBlueprint, testReplica, testWorker, cg, testCompanionID, ignoreReport)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Open() = %v, want %v", err, os.ErrNotExist)
	}
	if _, err := os.Stat(filepath.Join(cgroup.Root, control.CompanionCgroup(cg))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(cgroup) = %v, want %v", err, os.ErrNotExist)
	}
}
