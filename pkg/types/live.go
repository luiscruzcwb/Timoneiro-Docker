package types

import "time"

// ContainerRuntime is the live, inspect-derived state of a container.
type ContainerRuntime struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Image         string        `json:"image"`
	State         string        `json:"state"`  // running, exited, restarting, paused, created, dead
	Health        string        `json:"health"` // healthy, unhealthy, starting, none
	StartedAt     time.Time     `json:"startedAt"`
	CreatedAt     time.Time     `json:"createdAt"`
	UptimeSeconds int64         `json:"uptimeSeconds"`
	RestartCount  int           `json:"restartCount"`
	ExitCode      int           `json:"exitCode"`
	Ports         []PortMapping `json:"ports"`
	Networks      []string      `json:"networks"`
	Command       string        `json:"command"`
}

// PortMapping is a single published/exposed port of a container.
type PortMapping struct {
	PrivatePort uint16 `json:"privatePort"`
	PublicPort  uint16 `json:"publicPort,omitempty"`
	Type        string `json:"type"`
	IP          string `json:"ip,omitempty"`
}

// ContainerStats is a one-shot resource-usage snapshot of a container.
type ContainerStats struct {
	CPUPercent float64 `json:"cpuPercent"`
	MemUsed    uint64  `json:"memUsed"`
	MemLimit   uint64  `json:"memLimit"`
	MemPercent float64 `json:"memPercent"`
	NetRx      uint64  `json:"netRx"`
	NetTx      uint64  `json:"netTx"`
	PIDs       uint64  `json:"pids"`
}
