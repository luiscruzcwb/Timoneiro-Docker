package engine

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/luiscruzcwb/timoneiro/internal/db"
)

// agentHealth is the agent's GET /health answer. ContainerID and SelfUpdate
// are only sent by agents that can update their own container through a
// helper container; older agents leave them empty.
type agentHealth struct {
	Status      string `json:"status"`
	ContainerID string `json:"containerId"`
	SelfUpdate  bool   `json:"selfUpdate"`
	EngineID    string `json:"engineId"`
}

func fetchAgentHealth(env db.Environment) (agentHealth, error) {
	var h agentHealth
	err := callAgent(env, http.MethodGet, "/health", 10*time.Second, &h)
	return h, err
}

// isAgentImage reports whether image is the Timoneiro agent image, whatever
// the registry, tag or digest.
func isAgentImage(image string) bool {
	name := image
	if i := strings.Index(name, "@"); i >= 0 {
		name = name[:i]
	}
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	return name == "timoneiro-agent" || strings.HasSuffix(name, "/timoneiro-agent")
}

// isAgentSelf reports whether containerID/image is the agent container of env.
// Agents that do not report their container ID are matched by image name.
func isAgentSelf(h agentHealth, containerID, image string) bool {
	if h.ContainerID != "" {
		return h.ContainerID == containerID
	}
	return isAgentImage(image)
}

// errAgentCannotSelfUpdate is returned instead of asking an old agent to
// update itself, which would kill it mid-request (EOF) and leave it stopped.
var errAgentCannotSelfUpdate = errors.New("this agent version cannot update its own container: " +
	"update it once on its host (docker compose pull && docker compose up -d, or docker pull and recreate it); " +
	"newer agents update themselves")

// checkAgentSelfUpdate returns errAgentCannotSelfUpdate when record is the
// agent's own container and the agent cannot replace itself safely.
func checkAgentSelfUpdate(env db.Environment, record *db.ContainerRecord) error {
	if !isAgentImage(record.Image) {
		return nil
	}
	h, err := fetchAgentHealth(env)
	if err != nil {
		return nil // the update call itself will report the agent being down
	}
	if !h.SelfUpdate && isAgentSelf(h, record.ID, record.Image) {
		return errAgentCannotSelfUpdate
	}
	return nil
}

// waitAgentReplaced waits for an agent that handed its own update to a helper
// container to come back as a new container.
func waitAgentReplaced(env db.Environment, oldID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		h, err := fetchAgentHealth(env)
		// An empty ID also counts: after a rollback to an older agent image the
		// new container answers without reporting its ID.
		if err == nil && h.ContainerID != oldID {
			return nil
		}
	}
	return fmt.Errorf("agent did not come back within %s after updating itself; check the timoneiro-agent container on the host (docker ps -a)", timeout)
}
