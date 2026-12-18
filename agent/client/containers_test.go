package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/xhttp"
)

func writeExecStream(t *testing.T, w http.ResponseWriter, msgs ...agent.ExecResponse) {
	t.Helper()
	w.Header().Set(xhttp.HeaderContentType, agent.MediaTypeExecResponse.String())
	stream := agent.NewExecWriter(w)
	for _, msg := range msgs {
		if err := stream.Send(msg); err != nil {
			t.Fatalf("send: %v", err)
		}
	}
}

func serveContainerNoContent(t *testing.T, method, pattern string) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(route(method, pattern), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamContainer); id != "c1" {
			t.Errorf("container = %q, want %q", id, "c1")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return serveClient(t, mux)
}

func TestCreateContainer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternLeaseContainerList), func(w http.ResponseWriter, r *http.Request) {
		if l := r.PathValue(agent.ParamLease); l != "l1" {
			t.Errorf("lease = %q, want %q", l, "l1")
		}
		var info agent.ContainerInfo
		readBody(t, r, agent.MediaTypeContainerInfo, &info)
		if info.Image != "sha256:1" {
			t.Errorf("Image = %q, want %q", info.Image, "sha256:1")
		}
		if info.Profile != agent.ProfileBuild {
			t.Errorf("Profile = %q, want %q", info.Profile, agent.ProfileBuild)
		}
		w.Header().Set(xhttp.HeaderLocation, agent.ContainerPath("c1"))
		writeBody(t, w, http.StatusCreated, agent.MediaTypeContainer, agent.Container{ID: "c1"})
	})
	c := serveClient(t, mux)

	id, err := c.CreateContainer(context.Background(), "l1", "sha256:1", agent.ProfileBuild, agent.ExecOptions{})
	if err != nil {
		t.Fatalf("CreateContainer() = %v, want nil", err)
	}
	if id != "c1" {
		t.Errorf("CreateContainer() = %q, want %q", id, "c1")
	}
}

func TestCreateContainerImageNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternLeaseContainerList), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeImageNotFound, "image not found")
	})
	c := serveClient(t, mux)

	if _, err := c.CreateContainer(context.Background(), "l1", "sha256:1", agent.ProfileNone, agent.ExecOptions{}); !errors.Is(err, agent.ErrImageNotFound) {
		t.Errorf("CreateContainer() = %v, want %v", err, agent.ErrImageNotFound)
	}
}

func TestStartContainer(t *testing.T) {
	c := serveContainerNoContent(t, http.MethodPost, agent.PatternContainerStart)

	if err := c.StartContainer(context.Background(), "c1"); err != nil {
		t.Errorf("StartContainer() = %v, want nil", err)
	}
}

func TestStartContainerRunning(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerStart), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeContainerRunning, "container running")
	})
	c := serveClient(t, mux)

	if err := c.StartContainer(context.Background(), "c1"); !errors.Is(err, agent.ErrContainerRunning) {
		t.Errorf("StartContainer() = %v, want %v", err, agent.ErrContainerRunning)
	}
}

func TestStopContainer(t *testing.T) {
	c := serveContainerNoContent(t, http.MethodPost, agent.PatternContainerStop)

	if err := c.StopContainer(context.Background(), "c1"); err != nil {
		t.Errorf("StopContainer() = %v, want nil", err)
	}
}

func TestStopContainerNotRunning(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerStop), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeContainerNotRunning, "container not running")
	})
	c := serveClient(t, mux)

	if err := c.StopContainer(context.Background(), "c1"); !errors.Is(err, agent.ErrContainerNotRunning) {
		t.Errorf("StopContainer() = %v, want %v", err, agent.ErrContainerNotRunning)
	}
}

func TestExecContainerExitCode(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerExec), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamContainer); id != "c1" {
			t.Errorf("container = %q, want %q", id, "c1")
		}
		var req agent.ExecRequest
		readBody(t, r, agent.MediaTypeExecRequest, &req)
		if req.Command != "false" {
			t.Errorf("Command = %q, want %q", req.Command, "false")
		}
		if req.Options.Shell != "/bin/bash" {
			t.Errorf("Shell = %q, want %q", req.Options.Shell, "/bin/bash")
		}
		writeExecStream(t, w, agent.ExecResponse{
			Type: agent.ExecExit,
			Code: 3,
		})
	})
	c := serveClient(t, mux)

	code, err := c.ExecContainer(context.Background(), "c1", io.Discard, io.Discard, "false", agent.ExecOptions{Shell: "/bin/bash"})
	if err != nil {
		t.Fatalf("ExecContainer() = %v, want nil", err)
	}
	if code != 3 {
		t.Errorf("ExecContainer() = %d, want 3", code)
	}
}

func TestExecContainerOutput(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerExec), func(w http.ResponseWriter, r *http.Request) {
		writeExecStream(t, w,
			agent.ExecResponse{
				Type:   agent.ExecOutput,
				Stream: agent.StreamStdout,
				Data:   []byte("out\xff"),
			},
			agent.ExecResponse{
				Type:   agent.ExecOutput,
				Stream: agent.StreamStderr,
				Data:   []byte("err"),
			},
			agent.ExecResponse{Type: agent.ExecExit},
		)
	})
	c := serveClient(t, mux)

	var stdout, stderr bytes.Buffer
	code, err := c.ExecContainer(context.Background(), "c1", &stdout, &stderr, "x", agent.ExecOptions{})
	if err != nil {
		t.Fatalf("ExecContainer() = %v, want nil", err)
	}
	if code != 0 {
		t.Errorf("ExecContainer() = %d, want 0", code)
	}
	if stdout.String() != "out\xff" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "out\xff")
	}
	if stderr.String() != "err" {
		t.Errorf("stderr = %q, want %q", stderr.String(), "err")
	}
}

func TestExecContainerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerExec), func(w http.ResponseWriter, r *http.Request) {
		writeExecStream(t, w, agent.ExecResponse{
			Type: agent.ExecError,
			Error: &agent.Error{
				Code:    agent.ErrorCodeContainerNotRunning,
				Message: "container not running",
			},
		})
	})
	c := serveClient(t, mux)

	_, err := c.ExecContainer(context.Background(), "c1", io.Discard, io.Discard, "x", agent.ExecOptions{})
	if !errors.Is(err, agent.ErrContainerNotRunning) {
		t.Errorf("ExecContainer() = %v, want %v", err, agent.ErrContainerNotRunning)
	}
}

func TestExecContainerWithoutResult(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerExec), func(w http.ResponseWriter, r *http.Request) {
		writeExecStream(t, w)
	})
	c := serveClient(t, mux)

	_, err := c.ExecContainer(context.Background(), "c1", io.Discard, io.Discard, "x", agent.ExecOptions{})
	if !errors.Is(err, ErrCruxd) {
		t.Errorf("ExecContainer() = %v, want %v", err, ErrCruxd)
	}
}

func TestExecContainerUnknownStream(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerExec), func(w http.ResponseWriter, r *http.Request) {
		writeExecStream(t, w, agent.ExecResponse{
			Type:   agent.ExecOutput,
			Stream: "<bogus>",
		})
	})
	c := serveClient(t, mux)

	_, err := c.ExecContainer(context.Background(), "c1", io.Discard, io.Discard, "x", agent.ExecOptions{})
	if !errors.Is(err, ErrCruxd) {
		t.Errorf("ExecContainer() = %v, want %v", err, ErrCruxd)
	}
}

func TestImportContainerFiles(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerFiles), func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue(agent.ParamContainer); id != "c1" {
			t.Errorf("container = %q, want %q", id, "c1")
		}
		if data := readData(t, r, agent.MediaTypeFileTree); data != "tar" {
			t.Errorf("body = %q, want %q", data, "tar")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)

	if err := c.ImportContainerFiles(context.Background(), "c1", strings.NewReader("tar")); err != nil {
		t.Errorf("ImportContainerFiles() = %v, want nil", err)
	}
}

func TestReadContainerImageConfig(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodGet, agent.PatternContainerImageConfig), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeImageConfig, agent.ImageConfig{User: "container"})
	})
	c := serveClient(t, mux)

	cfg, err := c.ReadContainerImageConfig(context.Background(), "c1")
	if err != nil {
		t.Fatalf("ReadContainerImageConfig() = %v, want nil", err)
	}
	if cfg.User != "container" {
		t.Errorf("User = %q, want %q", cfg.User, "container")
	}
}

func TestUpdateContainerImageConfig(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPatch, agent.PatternContainerImageConfig), func(w http.ResponseWriter, r *http.Request) {
		var cfg agent.ImageConfig
		readBody(t, r, agent.MediaTypeImageConfig, &cfg)
		if cfg.User != "x" {
			t.Errorf("User = %q, want %q", cfg.User, "x")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	c := serveClient(t, mux)

	if err := c.UpdateContainerImageConfig(context.Background(), "c1", agent.ImageConfig{User: "x"}); err != nil {
		t.Errorf("UpdateContainerImageConfig() = %v, want nil", err)
	}
}

func TestCommitContainer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternContainerCommit), func(w http.ResponseWriter, r *http.Request) {
		var req agent.CommitRequest
		readBody(t, r, agent.MediaTypeCommitRequest, &req)
		if req.CreatedBy != "me" {
			t.Errorf("CreatedBy = %q, want %q", req.CreatedBy, "me")
		}
		w.Header().Set(xhttp.HeaderLocation, agent.ImagePath("sha256:2"))
		writeBody(t, w, http.StatusCreated, agent.MediaTypeImage, agent.Image{ID: "sha256:2"})
	})
	c := serveClient(t, mux)

	id, err := c.CommitContainer(context.Background(), "c1", "me")
	if err != nil {
		t.Fatalf("CommitContainer() = %v, want nil", err)
	}
	if id != "sha256:2" {
		t.Errorf("CommitContainer() = %q, want %q", id, "sha256:2")
	}
}

func TestRemoveContainer(t *testing.T) {
	c := serveContainerNoContent(t, http.MethodDelete, agent.PatternContainer)

	if err := c.RemoveContainer(context.Background(), "c1"); err != nil {
		t.Errorf("RemoveContainer() = %v, want nil", err)
	}
}

func TestRemoveContainerRunning(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodDelete, agent.PatternContainer), func(w http.ResponseWriter, r *http.Request) {
		writeError(t, w, agent.ErrorCodeContainerRunning, "container running")
	})
	c := serveClient(t, mux)

	if err := c.RemoveContainer(context.Background(), "c1"); !errors.Is(err, agent.ErrContainerRunning) {
		t.Errorf("RemoveContainer() = %v, want %v", err, agent.ErrContainerRunning)
	}
}
