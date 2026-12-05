package engine

import "testing"

func TestIsAgentImage(t *testing.T) {
	cases := map[string]bool{
		"ghcr.io/luiscruzcwb/timoneiro-agent:latest": true,
		"ghcr.io/luiscruzcwb/timoneiro-agent":        true,
		"timoneiro-agent:dev":                        true,
		"registry:5000/timoneiro-agent@sha256:abc":   true,
		"ghcr.io/luiscruzcwb/timoneiro:latest":       false,
		"nginx:alpine":                               false,
		"ghcr.io/someone/not-timoneiro-agent:latest": false,
		"registry:5000/timoneiro-agent-fork:1":       false,
	}
	for img, want := range cases {
		if got := isAgentImage(img); got != want {
			t.Errorf("isAgentImage(%q) = %v, want %v", img, got, want)
		}
	}
}

func TestIsAgentSelf(t *testing.T) {
	newAgent := agentHealth{ContainerID: "abc", SelfUpdate: true}
	if !isAgentSelf(newAgent, "abc", "anything") {
		t.Error("new agent: matching ID must be self")
	}
	if isAgentSelf(newAgent, "other", "ghcr.io/x/timoneiro-agent:latest") {
		t.Error("new agent: another agent container on the host is not self")
	}
	oldAgent := agentHealth{}
	if !isAgentSelf(oldAgent, "abc", "ghcr.io/x/timoneiro-agent:latest") {
		t.Error("old agent: agent image must be treated as self")
	}
	if isAgentSelf(oldAgent, "abc", "nginx") {
		t.Error("old agent: other images are not self")
	}
}
