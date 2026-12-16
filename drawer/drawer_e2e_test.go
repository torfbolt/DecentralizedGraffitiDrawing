package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func buildDrawer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "drawer")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer buildCancel()
	build := exec.CommandContext(buildCtx, "go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %s", err)
	}
	return bin
}

func fixturePath(t *testing.T) string {
	t.Helper()
	fixture, err := filepath.Abs(filepath.Join("..", "rocketpool", "graffiti.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture unavailable: %s", err)
	}
	return fixture
}

func runDrawer(t *testing.T, bin string, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestE2EInitialGraffitiWrite(t *testing.T) {
	bin := buildDrawer(t)
	fixture := fixturePath(t)

	out := filepath.Join(t.TempDir(), "graffiti.txt")
	cmd := exec.Command(bin,
		"-consensus_client=lighthouse",
		"-input_url="+fixture,
		"-output_file="+out,
		"-metrics_enabled=false",
		"-update_pixel_time=3600",
	)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %s", err)
	}

	var content string
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(out); err == nil {
			content = string(data)
			break
		}
		select {
		case <-time.After(100 * time.Millisecond):
		}
	}

	_ = stopProcess(cmd)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil && runtime.GOOS != "windows" {
			t.Errorf("drawer exited with %s", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("drawer did not exit after stop signal")
	}

	if !strings.HasPrefix(content, "default: ") {
		t.Errorf("graffiti file = %q, want lighthouse template starting with %q", content, "default: ")
	}
}

func stopProcess(cmd *exec.Cmd) error {
	if runtime.GOOS == "windows" {
		return cmd.Process.Kill()
	}
	return cmd.Process.Signal(syscall.SIGTERM)
}

func TestE2EVersionFlag(t *testing.T) {
	bin := buildDrawer(t)
	stdout, _, err := runDrawer(t, bin, "-version")
	if err != nil {
		t.Fatalf("-version should exit cleanly: %s", err)
	}
	found := false
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "drawer ") {
			found = true
		}
	}
	if !found {
		t.Errorf("-version output = %q, want a 'drawer <version>' line", stdout)
	}
}

func TestE2EInvalidConsensusClient(t *testing.T) {
	bin := buildDrawer(t)
	_, stderr, err := runDrawer(t, bin)
	if err == nil {
		t.Fatal("missing consensus client should fail")
	}
	if !strings.Contains(stderr, "consensus client") {
		t.Errorf("stderr = %q, want consensus client error", stderr)
	}
}

func TestE2ENimbusWithoutURL(t *testing.T) {
	bin := buildDrawer(t)
	_, stderr, err := runDrawer(t, bin, "-consensus_client=nimbus")
	if err == nil {
		t.Fatal("nimbus without URL should fail")
	}
	if !strings.Contains(stderr, "nimbus URL") {
		t.Errorf("stderr = %q, want nimbus URL error", stderr)
	}
}
