//go:build integration

package docker

import (
	"context"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestLiveDocker(t *testing.T) {
	project := os.Getenv("QA_MIDDLEWARE")
	if project == "" {
		t.Skip("请运行 scripts/test-live-middleware.sh")
	}
	id, socket := os.Getenv("QA_PROBE_ID"), os.Getenv("QA_DOCKER_SOCKET")
	if !regexp.MustCompile("^ahaqa[a-z0-9]{6,24}$").MatchString(project) || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) || socket == "" {
		t.Fatal("缺少专用探针身份或本机套接字")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	c, err := NewClient(Config{Transport: TransportLocal, SocketPath: socket})
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	defer c.Close()
	check(c.Ping(ctx))
	containers, err := c.ListContainers(ctx, true)
	check(err)
	name := project + "-probe-1"
	found := false
	for _, v := range containers {
		if v.FullID == id && v.ID == id[:12] && v.Name == name {
			found = true
		}
	}
	if !found {
		t.Fatal("列表中找不到完整 ID 对应的探针")
	}
	state := func(want string) {
		t.Helper()
		d, err := c.InspectContainer(ctx, id)
		check(err)
		if d.Name != name || d.State != want || len(d.Mounts) == 0 {
			t.Fatalf("探针详情异常 %q %q", d.Name, d.State)
		}
	}
	state("running")
	t.Run("resources", func(t *testing.T) {
		img, e := c.InspectImage(ctx, "redis:7.4-alpine")
		if e != nil || img.ID == "" {
			t.Fatalf("镜像 %v", e)
		}
		net, e := c.InspectNetwork(ctx, project+"_default")
		if e != nil || net.Name != project+"_default" {
			t.Fatalf("网络 %v", e)
		}
		vol, e := c.InspectVolume(ctx, project+"_probe")
		if e != nil || vol.Name != project+"_probe" {
			t.Fatalf("卷 %v", e)
		}
	})
	t.Run("logs", func(t *testing.T) {
		logs, e := c.GetContainerLogs(ctx, id, 10)
		if e != nil || !strings.Contains(logs, "qa-stdout") || !strings.Contains(logs, "qa-stderr") {
			t.Fatalf("日志 %q %v", logs, e)
		}
		sub, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		follow, e := c.FollowContainerLogs(sub, id, 1)
		if e != nil {
			t.Fatal(e)
		}
		defer follow.Close()
		// 两个独立的输出流由 Docker 异步合并，以引擎记录的最后一行为准。
		lines := strings.Split(strings.TrimSpace(logs), "\n")
		last := lines[len(lines)-1] + "\n"
		b := make([]byte, len(last))
		if _, e = io.ReadFull(follow, b); e != nil || string(b) != last {
			t.Fatalf("日志跟随 %q %v", b, e)
		}
	})
	t.Run("tty", func(t *testing.T) {
		ttyName := project + "-tty-1"
		want := "终端日志 tty-log\r\n"
		logs, e := c.GetContainerLogs(ctx, ttyName, 1)
		if e != nil || logs != want {
			t.Errorf("TTY 历史日志 %q %v", logs, e)
		}
		sub, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		rc, e := c.FollowContainerLogs(sub, ttyName, 1)
		if e != nil {
			t.Fatal(e)
		}
		defer rc.Close()
		buf := make([]byte, len(want))
		if _, e = io.ReadFull(rc, buf); e != nil || string(buf) != want {
			t.Errorf("TTY 跟随 %q %v", buf, e)
		}
	})
	t.Run("exec", func(t *testing.T) {
		execID, e := c.CreateExec(ctx, id, ExecCreateOptions{Cmd: []string{"/bin/sh", "-c", "read line; echo ok-$line"}, Tty: true, AttachStdin: true, AttachStdout: true, AttachStderr: true})
		if e != nil {
			t.Fatal(e)
		}
		conn, e := c.StartExec(ctx, execID, 80, 24)
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Close()
		timer := time.AfterFunc(8*time.Second, func() { conn.Close() })
		defer timer.Stop()
		if e = c.ResizeExec(ctx, execID, 100, 30); e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(conn, "hello\n"); e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(io.LimitReader(conn, 1024))
		if e != nil || !strings.Contains(string(b), "ok-hello") {
			t.Fatalf("执行结果 %q %v", b, e)
		}
	})
	check(c.RestartContainer(ctx, id))
	state("running")
	check(c.StopContainer(ctx, id))
	state("exited")
	check(c.StartContainer(ctx, id))
	state("running")
}
