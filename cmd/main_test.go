package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProcessFileConcurrency(t *testing.T) {
	for _, count := range []int{1, 2, 5} {
		t.Run(fmt.Sprintf("%d_tasks", count), func(t *testing.T) {
			dir := t.TempDir()
			tasks := make(map[Target]Task, count)
			started := make([]string, count)
			release := make([]string, count)
			completed := make([]string, count)

			for i := range count {
				started[i] = filepath.Join(dir, fmt.Sprintf("started-%d", i))
				release[i] = filepath.Join(dir, fmt.Sprintf("release-%d", i))
				completed[i] = filepath.Join(dir, fmt.Sprintf("completed-%d", i))
				// Every command announces its start, then waits for its own gate.
				// The bounded loop prevents a broken implementation from hanging tests.
				tasks[Target(fmt.Sprintf("task-%d", i))] = Task{Cmd: fmt.Sprintf(`
set -eu
: > %s
attempts=0
while [ ! -f %s ]; do
    attempts=$((attempts + 1))
    if [ "$attempts" -ge 200 ]; then
        exit 1
    fi
    sleep 0.05
done
: > %s
`, shellQuote(started[i]), shellQuote(release[i]), shellQuote(completed[i]))}
			}

			done := make(chan error, 1)
			go func() {
				done <- processFile(tasks)
			}()

			// Release blocked commands even if an assertion fails. Register this
			// after TempDir so commands finish before their files are removed.
			t.Cleanup(func() {
				for _, path := range release {
					if err := os.WriteFile(path, nil, 0o600); err != nil {
						t.Errorf("release command during cleanup: %v", err)
					}
				}
				select {
				case <-done:
				case <-time.After(15 * time.Second):
					t.Error("processFile did not stop after releasing all commands")
				}
			})

			// No gate is open yet: a sequential implementation cannot reach
			// this point with every command started.
			for _, path := range started {
				waitForFile(t, path)
			}
			assertProcessFileRunning(t, done)

			// Finish all but the last command. processFile must still wait for
			// the remaining command, not just whichever command finishes first.
			for i := 0; i < count-1; i++ {
				if err := os.WriteFile(release[i], nil, 0o600); err != nil {
					t.Fatal(err)
				}
				waitForFile(t, completed[i])
			}
			assertProcessFileRunning(t, done)

			if err := os.WriteFile(release[count-1], nil, 0o600); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				// Leave the result available for cleanup as well.
				done <- err
				if err != nil {
					t.Fatalf("processFile returned an error: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("processFile did not return after all commands were released")
			}
			for _, path := range completed {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("processFile returned before command completed: %s: %v", path, err)
				}
			}
		})
	}
}

func assertProcessFileRunning(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		done <- err
		t.Fatalf("processFile returned while commands were still blocked: %v", err)
	default:
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatalf("check command marker %s: %v", path, err)
		}
		select {
		case <-timeout.C:
			t.Fatalf("timed out waiting for command marker %s; commands may not be running concurrently", path)
		case <-ticker.C:
		}
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
