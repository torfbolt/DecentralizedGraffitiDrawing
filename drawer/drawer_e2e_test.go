package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestE2EInitialGraffitiWrite(t *testing.T) {
	fixture, err := filepath.Abs(filepath.Join("..", "rocketpool", "graffiti.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture unavailable: %s", err)
	}

	bin := filepath.Join(t.TempDir(), "drawer")
	buildCtx, buildCancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer buildCancel()
	build := exec.CommandContext(buildCtx, "go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %s", err)
	}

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

	_ = cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("drawer exited with %s", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("drawer did not exit after SIGTERM")
	}

	if !strings.HasPrefix(content, "default: ") {
		t.Errorf("graffiti file = %q, want lighthouse template starting with %q", content, "default: ")
	}
}