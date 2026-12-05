package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	dc "github.com/docker/docker/api/types/container"

	"github.com/luiscruzcwb/timoneiro/internal/db"
	"github.com/luiscruzcwb/timoneiro/pkg/container"
	t "github.com/luiscruzcwb/timoneiro/pkg/types"
)

// ErrAgentOutdated means the remote agent is older than the server and does
// not expose the requested endpoint (it answered 404 for a route it lacks).
var ErrAgentOutdated = errors.New("agent outdated")

// agentGet performs an authenticated GET against a remote agent and decodes
// the JSON body into v.
func (e *Engine) agentGet(env db.Environment, path string, v interface{}) error {
	base := strings.TrimRight(env.Host, "/")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	if env.Token != "" {
		req.Header.Set("Authorization", "Bearer "+env.Token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && strings.HasSuffix(path, "/stats") {
		// The stats route never answers 404 on a current agent: a 404 means
		// the agent predates live stats.
		return ErrAgentOutdated
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("agent returned %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// resolveEnv returns the environment that owns the given container id.
func (e *Engine) resolveEnv(containerID string) (*db.Environment, error) {
	rec, err := e.DB.GetContainerByID(containerID)
	if err != nil {
		return nil, fmt.Errorf("container %q not found: %w", containerID, err)
	}
	env, err := e.DB.GetEnvironment(rec.EnvironmentID)
	if err != nil {
		return nil, fmt.Errorf("environment %d not found: %w", rec.EnvironmentID, err)
	}
	return env, nil
}

// InspectContainer returns the live runtime state of a container, resolving
// whether it lives on a local/tcp Docker host or a remote agent.
func (e *Engine) InspectContainer(containerID string) (t.ContainerRuntime, error) {
	env, err := e.resolveEnv(containerID)
	if err != nil {
		return t.ContainerRuntime{}, err
	}
	if env.Type == "agent" {
		var info dc.InspectResponse
		if err := e.agentGet(*env, "/containers/"+containerID+"/inspect", &info); err != nil {
			return t.ContainerRuntime{}, err
		}
		return container.RuntimeFromInspect(&info), nil
	}
	cli, err := e.getClient(*env)
	if err != nil {
		return t.ContainerRuntime{}, err
	}
	c, err := cli.GetContainer(t.ContainerID(containerID))
	if err != nil {
		return t.ContainerRuntime{}, err
	}
	return container.RuntimeFromInspect(c.ContainerInfo()), nil
}

// StatsContainer returns a one-shot resource-usage snapshot for a container.
func (e *Engine) StatsContainer(containerID string) (t.ContainerStats, error) {
	env, err := e.resolveEnv(containerID)
	if err != nil {
		return t.ContainerStats{}, err
	}
	if env.Type == "agent" {
		var s t.ContainerStats
		if err := e.agentGet(*env, "/containers/"+containerID+"/stats", &s); err != nil {
			return t.ContainerStats{}, err
		}
		return s, nil
	}
	cli, err := e.getClient(*env)
	if err != nil {
		return t.ContainerStats{}, err
	}
	return cli.Stats(t.ContainerID(containerID))
}
