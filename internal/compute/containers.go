package compute

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/crex"
)

// Creates a container from the image, held by the lease.
func (c *client) CreateContainer(ctx context.Context, lease agent.LeaseID, image agent.ImageID, opts agent.ExecOptions) (agent.ContainerID, error) {
	var ctr agent.Container
	info := agent.ContainerInfo{
		Image:   image,
		Options: opts,
	}
	s := subject{
		lease: lease,
		image: image,
	}
	if err := c.call(ctx, http.MethodPost, agent.LeaseContainerListPath(lease), s, message{
		agent.MediaTypeContainerInfo,
		info,
	}, http.StatusCreated, message{
		agent.MediaTypeContainer,
		&ctr,
	}); err != nil {
		return "", err
	}
	return ctr.ID, nil
}

// Starts the main process of the container.
func (c *client) StartContainer(ctx context.Context, id agent.ContainerID) error {
	return c.call(ctx, http.MethodPost, agent.ContainerStartPath(id), subject{container: id}, message{}, http.StatusNoContent, message{})
}

// Stops the main process of the container.
func (c *client) StopContainer(ctx context.Context, id agent.ContainerID) error {
	return c.call(ctx, http.MethodPost, agent.ContainerStopPath(id), subject{container: id}, message{}, http.StatusNoContent, message{})
}

// Executes a command in the started container and returns its exit code.
//
// Output messages are written to stdout or stderr as they arrive. The stream
// must end with an exit or error message. A stream that ends without one is
// an error.
func (c *client) ExecContainer(ctx context.Context, id agent.ContainerID, stdout, stderr io.Writer, command string, opts agent.ExecOptions) (int, error) {
	req := agent.ExecRequest{
		Command: command,
		Options: opts,
	}
	resp, err := c.send(ctx, http.MethodPost, agent.ContainerExecPath(id), message{
		agent.MediaTypeExecRequest,
		req,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	s := subject{container: id}
	if err := checkResponse(resp, s, http.StatusOK, agent.MediaTypeExecResponse.String()); err != nil {
		return 0, err
	}
	return readExecStream(agent.NewExecReader(resp.Body), stdout, stderr, s)
}

// Writes the output messages of stream to stdout or stderr until the message
// that ends it, and returns the exit code that message gives.
//
// s names the container the command runs in.
func readExecStream(stream *agent.ExecReader, stdout, stderr io.Writer, s subject) (int, error) {
	for {
		msg, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return 0, crex.Newf(ErrCruxd, "exec stream ended without a result")
		}
		if err != nil {
			return 0, crex.Wrap(ErrCruxd, err)
		}
		if msg.Type != agent.ExecOutput {
			return execResult(msg, s)
		}
		if err := writeOutput(stdout, stderr, msg); err != nil {
			return 0, err
		}
	}
}

// Returns the exit code of msg, the message that ends an exec stream, or the
// failure it carries.
//
// s names the container the command runs in.
func execResult(msg agent.ExecResponse, s subject) (int, error) {
	switch msg.Type {
	case agent.ExecExit:
		return msg.Code, nil
	case agent.ExecError:
		if msg.Error == nil {
			return 0, crex.Newf(ErrCruxd, "exec error message without an error")
		}
		return 0, operationError(msg.Error, s)
	default:
		return 0, crex.Newf(ErrCruxd, "unknown exec message type %q", msg.Type)
	}
}

// Applies an uncompressed tar archive to the writable snapshot of the
// container.
func (c *client) ImportContainerFiles(ctx context.Context, id agent.ContainerID, r io.Reader) error {
	resp, err := c.do(ctx, http.MethodPost, agent.ContainerFilesPath(id), nil, agent.MediaTypeFileTree.String(), r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return checkResponse(resp, subject{container: id}, http.StatusNoContent, "")
}

// Returns the config of the image the container will commit.
func (c *client) ReadContainerImageConfig(ctx context.Context, id agent.ContainerID) (agent.ImageConfig, error) {
	var cfg agent.ImageConfig
	if err := c.call(ctx, http.MethodGet, agent.ContainerImageConfigPath(id), subject{container: id}, message{}, http.StatusOK, message{
		agent.MediaTypeImageConfig,
		&cfg,
	}); err != nil {
		return agent.ImageConfig{}, err
	}
	return cfg, nil
}

// Sets the config of the image the container will commit.
func (c *client) UpdateContainerImageConfig(ctx context.Context, id agent.ContainerID, cfg agent.ImageConfig) error {
	return c.call(ctx, http.MethodPatch, agent.ContainerImageConfigPath(id), subject{container: id}, message{
		agent.MediaTypeImageConfig,
		cfg,
	}, http.StatusNoContent, message{})
}

// Creates an image from the current state of the container.
func (c *client) CommitContainer(ctx context.Context, id agent.ContainerID, createdBy string) (agent.ImageID, error) {
	var img agent.Image
	if err := c.call(ctx, http.MethodPost, agent.ContainerCommitPath(id), subject{container: id}, message{
		agent.MediaTypeCommitRequest,
		agent.CommitRequest{
			CreatedBy: createdBy,
		},
	}, http.StatusCreated, message{
		agent.MediaTypeImage,
		&img,
	}); err != nil {
		return "", err
	}
	return img.ID, nil
}

// Removes the container and its writable snapshot.
func (c *client) RemoveContainer(ctx context.Context, id agent.ContainerID) error {
	return c.call(ctx, http.MethodDelete, agent.ContainerPath(id), subject{container: id}, message{}, http.StatusNoContent, message{})
}

// Writes the data of an output message to the writer for its channel.
func writeOutput(stdout, stderr io.Writer, msg agent.ExecResponse) error {
	var w io.Writer
	switch msg.Channel {
	case agent.ChannelStdout:
		w = stdout
	case agent.ChannelStderr:
		w = stderr
	default:
		return crex.Newf(ErrCruxd, "unknown output channel %q", msg.Channel)
	}
	if _, err := w.Write(msg.Data); err != nil {
		return crex.Wrap(ErrCruxd, err)
	}
	return nil
}
