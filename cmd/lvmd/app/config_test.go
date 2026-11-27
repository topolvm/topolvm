package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfFileLVMCommandWarningThreshold(t *testing.T) {
	orig := *config
	t.Cleanup(func() { *config = orig })

	for _, tc := range []struct {
		name    string
		content string
		set     bool
		want    time.Duration
	}{
		{name: "not set", content: "socket-name: /run/topolvm/lvmd.sock\n"},
		{name: "set", content: "lvm-command-warning-threshold: 90s\n", set: true, want: 90 * time.Second},
		{name: "disabled", content: "lvm-command-warning-threshold: 0s\n", set: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			*config = orig
			path := filepath.Join(t.TempDir(), "lvmd.yaml")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := loadConfFile(context.Background(), path); err != nil {
				t.Fatal(err)
			}

			got := config.LVMCommandWarningThreshold
			if !tc.set {
				if got != nil {
					t.Errorf("expected no threshold, got %v", got.Duration)
				}
				return
			}
			if got == nil || got.Duration != tc.want {
				t.Errorf("expected threshold %v, got %v", tc.want, got)
			}
		})
	}
}
