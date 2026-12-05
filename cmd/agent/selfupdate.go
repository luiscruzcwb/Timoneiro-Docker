package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/docker/errdefs"
	log "github.com/sirupsen/logrus"

	tcontainer "github.com/luiscruzcwb/timoneiro/pkg/container"
	t "github.com/luiscruzcwb/timoneiro/pkg/types"
)

// An agent cannot update its own container in-process: stopping the old
// container kills the agent before the new one is created, the server sees
// the connection drop (EOF) and the agent may be left stopped. Instead, the
// agent hands the job to a short-lived helper container that runs this same
// binary with the "self-update" subcommand and recreates the agent from the
// outside.

const helperCommand = "self-update"

// selfInfo describes the container the agent itself runs in.
type selfInfo struct {
	ID      string
	ImageID string
	Binds   []string // Docker socket mounts the helper needs
}

var mountinfoIDRe = regexp.MustCompile(`/containers/([0-9a-f]{64})/`)

// detectSelf finds the agent's own container. Docker mounts
// /etc/hostname from /var/lib/docker/containers/<id>/, which shows up in
// /proc/self/mountinfo even with a custom hostname; the hostname (the short
// ID by default) is the fallback. Returns nil when not running in a container.
func detectSelf(ctx context.Context, cli *dockerclient.Client) *selfInfo {
	var candidates []string
	if b, err := os.ReadFile("/proc/self/mountinfo"); err == nil {
		if m := mountinfoIDRe.FindSubmatch(b); m != nil {
			candidates = append(candidates, string(m[1]))
		}
	}
	hostname, _ := os.Hostname()
	if hostname != "" {
		candidates = append(candidates, hostname)
	}
	for _, cand := range candidates {
		info, err := cli.ContainerInspect(ctx, cand)
		if err != nil || !strings.HasPrefix(info.ID, cand) {
			// A hostname that is merely another container's name must not match.
			continue
		}
		s := &selfInfo{ID: info.ID, ImageID: info.Image}
		for _, m := range info.Mounts {
			if strings.HasSuffix(m.Destination, "docker.sock") {
				s.Binds = append(s.Binds, m.Source+":"+m.Destination)
			}
		}
		return s
	}
	return nil
}

// spawnHelper starts the helper container that performs the update or
// rollback of the agent's own container. args are passed to the subcommand.
//
// The helper prefers the image the agent runs right now (known to contain
// the subcommand). With the containerd image store that image may no longer
// be addressable by ID once its tag moved to the new version, so the image
// by name (imageName) is the fallback.
func (s *selfInfo) spawnHelper(ctx context.Context, cli *dockerclient.Client, imageName string, args ...string) error {
	var lastErr error
	for _, image := range []string{s.ImageID, imageName} {
		if image == "" {
			continue
		}
		err := s.startHelper(ctx, cli, image, args)
		if err == nil {
			return nil
		}
		lastErr = err
		if !errdefs.IsNotFound(err) {
			return err
		}
		log.Warnf("Helper image %s not available, trying next: %v", image, err)
	}
	return lastErr
}

func (s *selfInfo) startHelper(ctx context.Context, cli *dockerclient.Client, image string, args []string) error {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "DOCKER_") {
			env = append(env, kv)
		}
	}
	network := container.NetworkMode("none")
	if os.Getenv("DOCKER_HOST") != "" {
		network = "host" // a TCP Docker host may only be reachable from the host network
	}
	name := "timoneiro-agent-updater-" + strconv.FormatInt(time.Now().Unix(), 10)
	created, err := cli.ContainerCreate(ctx,
		&container.Config{
			Image:  image,
			Cmd:    append([]string{helperCommand}, args...),
			Env:    env,
			Labels: map[string]string{"dev.timoneiro.enable": "false"},
		},
		&container.HostConfig{Binds: s.Binds, NetworkMode: network},
		nil, nil, name)
	if err != nil {
		return fmt.Errorf("create helper container from %s: %w", image, err)
	}
	if err := cli.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		_ = cli.ContainerRemove(ctx, created.ID, container.RemoveOptions{Force: true})
		return fmt.Errorf("start helper container: %w", err)
	}
	log.Infof("Self-%s handed to helper container %s", args[0], name)
	return nil
}

// runHelper is the entrypoint of the helper container:
//
//	self-update update <container-id>
//	self-update rollback <container-id> <image>
//
// The agent is the only way the server reaches this host, so the helper must
// never leave it removed: if the new container cannot be created, it puts the
// agent back on the image it was running.
func runHelper(args []string) int {
	if len(args) < 2 || (args[0] != "update" && args[0] != "rollback") || (args[0] == "rollback" && len(args) < 3) {
		log.Errorf("usage: %s update <id> | rollback <id> <image>", helperCommand)
		return 2
	}
	// Give the agent time to send its 202 to the server before it is stopped.
	time.Sleep(3 * time.Second)

	cli := tcontainer.NewClient(tcontainer.ClientOptions{WarnOnHeadFailed: tcontainer.WarnNever})
	c, err := cli.GetContainer(t.ContainerID(args[1]))
	if err != nil {
		log.Errorf("Agent container %s not found: %v", args[1], err)
		return 1
	}
	info := c.ContainerInfo()
	oldImage := info.Image // image ID the agent runs now
	target := info.Config.Image
	if args[0] == "rollback" {
		target = args[2]
		if err := cli.PullImageByName(context.Background(), target); err != nil {
			log.Warnf("Could not pull %s: %v — trying the local copy", target, err)
		}
	}

	if !c.ToRestart() {
		c.SetStale(true)
	}
	if err := cli.StopContainer(c, 30*time.Second); err != nil {
		log.Errorf("Could not stop the agent, nothing changed: %v", err)
		return 1
	}

	info.Config.Image = target
	newID, err := startSafely(cli, c)
	if err == nil {
		log.Infof("Agent %s done (%s), new container %s", args[0], target, newID.ShortID())
		removeSelf()
		return 0
	}
	log.Errorf("Could not create the agent from %s: %v — restoring the previous image", target, err)

	info.Config.Image = oldImage
	if _, rerr := startSafely(cli, c); rerr != nil {
		log.Errorf("RESTORE FAILED, the agent is not running: %v. Recreate it on this host by hand.", rerr)
		return 1
	}
	log.Warnf("Agent restored on its previous image; %s was not applied", args[0])
	return 1
}

// startSafely recreates c and turns a panic into an error, so a failure never
// skips the restore step.
func startSafely(cli tcontainer.Client, c t.Container) (id t.ContainerID, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic while creating container: %v", r)
		}
	}()
	return cli.StartContainer(c)
}

// removeSelf deletes this finished helper container. The new agent starts
// while the helper is still running, so its startup cleanup cannot do it.
func removeSelf() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cli, err := dockerclient.NewClientWithOpts(dockerclient.FromEnv, dockerclient.WithAPIVersionNegotiation())
	if err != nil {
		return
	}
	defer cli.Close()
	if me := detectSelf(ctx, cli); me != nil {
		_ = cli.ContainerRemove(ctx, me.ID, container.RemoveOptions{Force: true})
	}
}

// cleanupHelpers removes helper containers that finished successfully. Failed
// ones are kept so their logs explain what went wrong.
func cleanupHelpers(ctx context.Context, cli *dockerclient.Client) {
	list, err := cli.ContainerList(ctx, container.ListOptions{All: true, Filters: filters.NewArgs(
		filters.Arg("name", "timoneiro-agent-updater-"),
		filters.Arg("status", "exited"),
	)})
	if err != nil {
		return
	}
	for _, h := range list {
		info, err := cli.ContainerInspect(ctx, h.ID)
		if err != nil || info.State == nil || info.State.ExitCode != 0 {
			continue
		}
		_ = cli.ContainerRemove(ctx, h.ID, container.RemoveOptions{})
	}
}
