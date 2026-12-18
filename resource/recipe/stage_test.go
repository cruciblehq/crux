package recipe

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

// Only the methods a stage calls are implemented; any other call panics on the nil interface.
type fakeAgent struct {
	agent.Agent
	imported  []byte
	importErr error
	lease     agent.LeaseID
	profile   agent.Profile
	exitCode  int
	createdBy string
	commitErr error
	removed   []agent.ContainerID
}

func (f *fakeAgent) ImportImage(_ context.Context, lease agent.LeaseID, r io.Reader) (agent.ImageID, error) {
	f.lease = lease
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	f.imported = data
	if f.importErr != nil {
		return "", f.importErr
	}
	return "img", nil
}

func (f *fakeAgent) CreateContainer(_ context.Context, _ agent.LeaseID, _ agent.ImageID, profile agent.Profile, _ agent.ExecOptions) (agent.ContainerID, error) {
	f.profile = profile
	return "ctr", nil
}

func (f *fakeAgent) StartContainer(context.Context, agent.ContainerID) error {
	return nil
}

func (f *fakeAgent) StopContainer(context.Context, agent.ContainerID) error {
	return nil
}

func (f *fakeAgent) ExecContainer(context.Context, agent.ContainerID, io.Writer, io.Writer, string, agent.ExecOptions) (int, error) {
	return f.exitCode, nil
}

func (f *fakeAgent) CommitContainer(_ context.Context, _ agent.ContainerID, createdBy string) (agent.ImageID, error) {
	f.createdBy = createdBy
	if f.commitErr != nil {
		return "", f.commitErr
	}
	return "committed", nil
}

func (f *fakeAgent) RemoveContainer(_ context.Context, id agent.ContainerID) error {
	f.removed = append(f.removed, id)
	return nil
}

func TestRunStageScratch(t *testing.T) {
	a := &fakeAgent{}
	b := &Builder{agent: a}
	images := map[string]agent.ImageID{}
	ctr, err := b.runStage(context.Background(), "lease", 1, &manifest.Stage{}, images)
	if err != nil {
		t.Fatalf("runStage() = %v", err)
	}
	if ctr != "ctr" {
		t.Errorf("container = %q, want %q", ctr, "ctr")
	}
	if a.lease != "lease" {
		t.Errorf("lease = %q, want %q", a.lease, "lease")
	}
	if a.profile != agent.ProfileBuild {
		t.Errorf("profile = %q, want %q", a.profile, agent.ProfileBuild)
	}
	if len(images) != 0 || len(a.removed) != 0 {
		t.Errorf("images = %v, removed = %v, want neither", images, a.removed)
	}
}

func TestRunStageScratchImportsScratchImage(t *testing.T) {
	a := &fakeAgent{}
	b := &Builder{agent: a}
	if _, err := b.runStage(context.Background(), "lease", 1, &manifest.Stage{}, map[string]agent.ImageID{}); err != nil {
		t.Fatalf("runStage() = %v", err)
	}
	if _, err := tar.NewReader(bytes.NewReader(a.imported)).Next(); err != nil {
		t.Errorf("imported image is not a tar archive: %v", err)
	}
}

func TestRunStageNamedCommits(t *testing.T) {
	a := &fakeAgent{}
	b := &Builder{agent: a}
	images := map[string]agent.ImageID{}
	if _, err := b.runStage(context.Background(), "lease", 1, &manifest.Stage{Name: "base"}, images); err != nil {
		t.Fatalf("runStage() = %v", err)
	}
	if images["base"] != "committed" {
		t.Errorf("images[base] = %q, want %q", images["base"], "committed")
	}
	if a.createdBy != "crux: stage base" {
		t.Errorf("created by = %q, want %q", a.createdBy, "crux: stage base")
	}
}

func TestRunStageImportFails(t *testing.T) {
	a := &fakeAgent{
		importErr: crex.Fail(agent.ErrLeaseNotFound).Reason("lease %s does not exist", "lease").Err(),
	}
	b := &Builder{agent: a}
	_, err := b.runStage(context.Background(), "lease", 1, &manifest.Stage{}, map[string]agent.ImageID{})
	if !errors.Is(err, ErrBuild) || !errors.Is(err, agent.ErrLeaseNotFound) {
		t.Errorf("runStage() = %v, want %v and %v", err, ErrBuild, agent.ErrLeaseNotFound)
	}
}

func TestRunStageFailedStep(t *testing.T) {
	a := &fakeAgent{
		exitCode: 2,
	}
	b := &Builder{agent: a}
	stage := &manifest.Stage{
		Steps: []manifest.Step{{Run: "false"}},
	}
	_, err := b.runStage(context.Background(), "lease", 1, stage, map[string]agent.ImageID{})
	if !errors.Is(err, ErrStepFailed) || !errors.Is(err, ErrBuild) {
		t.Errorf("runStage() = %v, want %v and %v", err, ErrStepFailed, ErrBuild)
	}
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("blame = %q, want %q", got, crex.BlameUser)
	}
	if got, want := crex.Reason(err), `command exited with code 2 (at stage "1" > line 0)`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if len(a.removed) != 1 || a.removed[0] != "ctr" {
		t.Errorf("removed = %v, want [ctr]", a.removed)
	}
}

func TestRunStageCommitFails(t *testing.T) {
	a := &fakeAgent{
		commitErr: crex.Fail(agent.ErrContainerNotFound).Reason("the container is gone").Err(),
	}
	b := &Builder{agent: a}
	_, err := b.runStage(context.Background(), "lease", 1, &manifest.Stage{Name: "base"}, map[string]agent.ImageID{})
	if !errors.Is(err, ErrBuild) || !errors.Is(err, agent.ErrContainerNotFound) {
		t.Errorf("runStage() = %v, want %v and %v", err, ErrBuild, agent.ErrContainerNotFound)
	}
	if len(a.removed) != 1 || a.removed[0] != "ctr" {
		t.Errorf("removed = %v, want [ctr]", a.removed)
	}
}
