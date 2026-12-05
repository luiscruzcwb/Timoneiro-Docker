package container

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	dc "github.com/docker/docker/api/types/container"

	t "github.com/luiscruzcwb/timoneiro/pkg/types"
)

// statsAPI is the minimal subset of the Docker API needed to read stats.
// Both the server's SDK client and the agent's raw client satisfy it.
type statsAPI interface {
	ContainerStats(ctx context.Context, containerID string, stream bool) (dc.StatsResponseReader, error)
}

// ReadStats reads two streamed frames so CPU usage can be derived from the
// delta between consecutive samples (a single one-shot frame has no baseline).
func ReadStats(ctx context.Context, api statsAPI, id string) (t.ContainerStats, error) {
	resp, err := api.ContainerStats(ctx, id, true)
	if err != nil {
		return t.ContainerStats{}, err
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	var v dc.StatsResponse
	if err := dec.Decode(&v); err != nil {
		return t.ContainerStats{}, err
	}
	// Second frame carries PreCPUStats populated from the first; ignore a
	// decode error (e.g. a stopped container only emits one frame).
	_ = dec.Decode(&v)
	return computeStats(v), nil
}

func computeStats(v dc.StatsResponse) t.ContainerStats {
	out := t.ContainerStats{}

	cpuDelta := float64(v.CPUStats.CPUUsage.TotalUsage) - float64(v.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(v.CPUStats.SystemUsage) - float64(v.PreCPUStats.SystemUsage)
	cpus := float64(v.CPUStats.OnlineCPUs)
	if cpus == 0 {
		cpus = float64(len(v.CPUStats.CPUUsage.PercpuUsage))
	}
	if cpus == 0 {
		cpus = 1
	}
	if sysDelta > 0 && cpuDelta > 0 {
		out.CPUPercent = (cpuDelta / sysDelta) * cpus * 100.0
	}

	mem := v.MemoryStats.Usage
	if inactive, ok := v.MemoryStats.Stats["inactive_file"]; ok && inactive < mem {
		mem -= inactive
	} else if cache, ok := v.MemoryStats.Stats["cache"]; ok && cache < mem {
		mem -= cache
	}
	out.MemUsed = mem
	out.MemLimit = v.MemoryStats.Limit
	if v.MemoryStats.Limit > 0 {
		out.MemPercent = float64(mem) / float64(v.MemoryStats.Limit) * 100.0
	}

	for _, n := range v.Networks {
		out.NetRx += n.RxBytes
		out.NetTx += n.TxBytes
	}
	out.PIDs = v.PidsStats.Current
	return out
}

// RuntimeFromInspect maps a Docker inspect response to the live runtime shape
// surfaced by the API (state, health, uptime, ports, …).
func RuntimeFromInspect(info *dc.InspectResponse) t.ContainerRuntime {
	// Non-nil slices so the JSON carries [] instead of null (stopped
	// containers have no port bindings).
	rt := t.ContainerRuntime{Ports: []t.PortMapping{}, Networks: []string{}}
	if info == nil {
		return rt
	}
	rt.ID = info.ID
	rt.Name = strings.TrimPrefix(info.Name, "/")
	if info.Config != nil {
		rt.Image = info.Config.Image
		rt.Command = strings.Join(info.Config.Cmd, " ")
	}
	if info.State != nil {
		rt.State = info.State.Status
		rt.ExitCode = info.State.ExitCode
		if info.State.Health != nil {
			rt.Health = info.State.Health.Status
		} else {
			rt.Health = "none"
		}
		if ts, err := time.Parse(time.RFC3339Nano, info.State.StartedAt); err == nil {
			rt.StartedAt = ts
			if info.State.Running {
				rt.UptimeSeconds = int64(time.Since(ts).Seconds())
			}
		}
	}
	rt.RestartCount = info.RestartCount
	if ct, err := time.Parse(time.RFC3339Nano, info.Created); err == nil {
		rt.CreatedAt = ct
	}
	if info.NetworkSettings != nil {
		for p, bindings := range info.NetworkSettings.Ports {
			pm := t.PortMapping{Type: p.Proto(), PrivatePort: uint16(p.Int())}
			if len(bindings) > 0 {
				if pub, err := strconv.Atoi(bindings[0].HostPort); err == nil {
					pm.PublicPort = uint16(pub)
				}
				pm.IP = bindings[0].HostIP
			}
			rt.Ports = append(rt.Ports, pm)
		}
		for name := range info.NetworkSettings.Networks {
			rt.Networks = append(rt.Networks, name)
		}
	}
	return rt
}
