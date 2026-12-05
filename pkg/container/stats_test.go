package container

import (
	"math"
	"testing"

	dc "github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
)

func TestComputeStats(t *testing.T) {
	var v dc.StatsResponse
	v.PreCPUStats.CPUUsage.TotalUsage = 1_000
	v.PreCPUStats.SystemUsage = 10_000
	v.CPUStats.CPUUsage.TotalUsage = 2_000 // +1000
	v.CPUStats.SystemUsage = 20_000        // +10000
	v.CPUStats.OnlineCPUs = 4
	v.MemoryStats.Usage = 300
	v.MemoryStats.Limit = 1000
	v.MemoryStats.Stats = map[string]uint64{"inactive_file": 100}
	v.Networks = map[string]dc.NetworkStats{"a": {RxBytes: 5, TxBytes: 7}, "b": {RxBytes: 1, TxBytes: 1}}
	v.PidsStats.Current = 12

	s := computeStats(v)
	if math.Abs(s.CPUPercent-40) > 0.001 { // 1000/10000 * 4 cpus * 100
		t.Errorf("cpu = %v, want 40", s.CPUPercent)
	}
	if s.MemUsed != 200 || math.Abs(s.MemPercent-20) > 0.001 {
		t.Errorf("mem = %d (%v%%), want 200 (20%%)", s.MemUsed, s.MemPercent)
	}
	if s.NetRx != 6 || s.NetTx != 8 || s.PIDs != 12 {
		t.Errorf("net/pids = %d/%d/%d", s.NetRx, s.NetTx, s.PIDs)
	}
}

func TestComputeStatsNoBaseline(t *testing.T) {
	// A stopped container emits zeroed frames: no NaN/Inf, no divide by zero.
	s := computeStats(dc.StatsResponse{})
	if s.CPUPercent != 0 || s.MemPercent != 0 {
		t.Errorf("want zeros, got %+v", s)
	}
}

func TestRuntimeFromInspectNoPorts(t *testing.T) {
	rt := RuntimeFromInspect(&dc.InspectResponse{ContainerJSONBase: &dc.ContainerJSONBase{}})
	if rt.Ports == nil || rt.Networks == nil {
		t.Fatalf("slices must be non-nil to serialize as [], got %+v", rt)
	}
}

func TestIsDisabledByLabel(t *testing.T) {
	cases := []struct {
		labels map[string]string
		want   bool
	}{
		{nil, false},
		{map[string]string{"dev.timoneiro.enable": "false"}, true},
		{map[string]string{"dev.timoneiro.enable": "FALSE"}, true},
		{map[string]string{"dev.timoneiro.enable": "0"}, true},
		{map[string]string{"dev.timoneiro.enable": "true"}, false},
		{map[string]string{"dev.timoneiro.enable": "garbage"}, false},
	}
	for _, c := range cases {
		if got := IsDisabledByLabel(c.labels); got != c.want {
			t.Errorf("IsDisabledByLabel(%v) = %v, want %v", c.labels, got, c.want)
		}
	}
}

func TestGetCreateConfigWithoutImageInfo(t *testing.T) {
	// With the containerd image store the old image may be gone when the
	// container is recreated: this used to panic after the old container had
	// already been removed.
	info := &dc.InspectResponse{
		ContainerJSONBase: &dc.ContainerJSONBase{
			Name:       "/agent",
			HostConfig: &dc.HostConfig{PortBindings: nat.PortMap{"1895/tcp": nil}},
		},
		Config: &dc.Config{Image: "ghcr.io/x/timoneiro-agent:latest", Env: []string{"A=1"}},
	}
	cfg := NewContainer(info, nil).GetCreateConfig()
	if cfg.Image != "ghcr.io/x/timoneiro-agent:latest" || len(cfg.Env) != 1 {
		t.Errorf("config not preserved: %+v", cfg)
	}
	if _, ok := cfg.ExposedPorts["1895/tcp"]; !ok {
		t.Error("published port must stay exposed")
	}
}
