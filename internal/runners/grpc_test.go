package runners

import (
	"context"
	"io/fs"
	"os"
	"syscall"
	"testing"
	"time"

	"google.golang.org/grpc"
)

func modeAndGroup(t *testing.T, path string) (fs.FileMode, int) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm(), int(info.Sys().(*syscall.Stat_t).Gid)
}

// otherGroup returns a group that the test can give files to and that they don't have yet.
func otherGroup(t *testing.T, current int) int {
	t.Helper()
	if os.Getuid() == 0 {
		return current + 1
	}
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, gid := range groups {
		if gid != current && gid != 0 {
			return gid
		}
	}
	t.Skip("needs root or a second group")
	return 0
}

func startGRPCRunner(t *testing.T, sockFile string, gid int, registrationDir string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	runner := NewGRPCRunner(grpc.NewServer(), sockFile, false, gid, registrationDir)
	go func() { done <- runner.Start(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("runner failed: %v", err)
		}
	})
}

func TestGRPCRunnerSidecarGID(t *testing.T) {
	// The paths are relative because t.TempDir can exceed the length limit of a UNIX domain socket path.
	t.Chdir(t.TempDir())
	sockFile, registrationDir := "csi.sock", "registration"
	if err := os.Mkdir(registrationDir, 0755); err != nil {
		t.Fatal(err)
	}
	_, current := modeAndGroup(t, registrationDir)
	gid := otherGroup(t, current)

	startGRPCRunner(t, sockFile, gid, registrationDir)

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sockFile); err == nil {
			if mode, group := modeAndGroup(t, sockFile); mode == 0660 && group == gid {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the socket was not given to the sidecars' group")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if mode, group := modeAndGroup(t, registrationDir); mode != 0770 || group != gid {
		t.Errorf("registration directory: got %v with group %d, want 0770 with group %d", mode, group, gid)
	}
}

func TestGRPCRunnerWithoutSidecarGID(t *testing.T) {
	t.Chdir(t.TempDir())
	sockFile, registrationDir := "csi.sock", "registration"
	if err := os.Mkdir(registrationDir, 0755); err != nil {
		t.Fatal(err)
	}
	wantMode, wantGroup := modeAndGroup(t, registrationDir)

	startGRPCRunner(t, sockFile, 0, registrationDir)

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sockFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the runner did not listen")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if mode, group := modeAndGroup(t, registrationDir); mode != wantMode || group != wantGroup {
		t.Errorf("registration directory: got %v with group %d, want %v with group %d", mode, group, wantMode, wantGroup)
	}
}
