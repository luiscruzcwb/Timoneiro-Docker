package engine

import (
	"context"
	"time"

	dockerclient "github.com/docker/docker/client"
	log "github.com/sirupsen/logrus"

	"github.com/luiscruzcwb/timoneiro/internal/db"
)

// DockerEngineID returns the unique ID of the Docker engine env points to
// (the "ID" of docker info). Two environments with the same ID are the same
// Docker: checking both would make their containers overwrite each other,
// since a container is identified by its Docker ID. Agents older than this
// field answer with an empty ID, which disables the check for them.
func DockerEngineID(env db.Environment) (string, error) {
	if env.Type == "agent" {
		h, err := fetchAgentHealth(env)
		return h.EngineID, err
	}
	cli, err := dockerclient.NewClientWithOpts(dockerclient.WithHost(env.Host), dockerclient.WithAPIVersionNegotiation())
	if err != nil {
		return "", err
	}
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := cli.Info(ctx)
	if err != nil {
		return "", err
	}
	return info.ID, nil
}

// duplicateEnvs tracks the Docker engines already checked in one cycle.
type duplicateEnvs map[string]string // engine ID -> environment name

// skip refreshes env's stored engine ID and reports whether env points to a
// Docker already checked under another environment in this cycle.
func (e *Engine) skipDuplicate(seen duplicateEnvs, env db.Environment) bool {
	id, err := DockerEngineID(env)
	if err != nil || id == "" {
		return false // unreachable or old agent: the normal check reports it
	}
	if id != env.EngineID {
		if err := e.DB.SetEnvironmentEngineID(env.ID, id); err != nil {
			log.Warnf("Engine[%s]: could not store Docker engine ID: %v", env.Name, err)
		}
	}
	if first, dup := seen[id]; dup {
		log.Warnf("Engine[%s]: same Docker as environment %q, skipping it so their containers do not mix; remove one of them in Settings", env.Name, first)
		return true
	}
	seen[id] = env.Name
	return false
}
