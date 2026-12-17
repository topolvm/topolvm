package command

import (
	"context"
	"errors"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"testing"

	"github.com/go-logr/logr/testr"
	"github.com/topolvm/topolvm"
	"github.com/topolvm/topolvm/internal/lvmd/testutils"
	ctrl "sigs.k8s.io/controller-runtime"
)

func TestVG_CreateVolume(t *testing.T) {
	ctx := ctrl.LoggerInto(context.Background(), testr.New(t))
	vg, _ := setupVG(ctx, t, 2)

	t.Run("create volume with multiple of Sector Size is fine", func(t *testing.T) {
		err := vg.CreateVolume(ctx, "test1", uint64(topolvm.MinimumSectorSize), []string{"tag"}, 0, "", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		vol, err := vg.FindVolume(ctx, "test1")
		if err != nil {
			t.Fatal(err)
		}
		if vol.Size()%uint64(topolvm.MinimumSectorSize) != 0 {
			t.Fatalf("expected size to be multiple of sector size %d, got %d", uint64(topolvm.MinimumSectorSize), vol.Size())
		}
		if err := vg.RemoveVolume(ctx, "test1"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("create volume with size not multiple of sector Size to get rejected", func(t *testing.T) {
		err := vg.CreateVolume(ctx, "test1", uint64(topolvm.MinimumSectorSize)+1, []string{"tag"}, 0, "", nil, nil)
		if !errors.Is(err, ErrNoMultipleOfSectorSize) {
			t.Fatalf("expected error to be %v, got %v", ErrNoMultipleOfSectorSize, err)
		}
	})

	t.Run("create volume with stripe is fine", func(t *testing.T) {
		err := vg.CreateVolume(ctx, "test2", 1<<30, nil, 2, "4k", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = vg.FindVolume(ctx, "test2")
		if err != nil {
			t.Fatal(err)
		}

		err = vg.CreateVolume(ctx, "test3", 1<<30, nil, 2, "4M", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = vg.FindVolume(ctx, "test3")
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestVG_CreateVolumeWithPhysicalVolumes(t *testing.T) {
	ctx := ctrl.LoggerInto(context.Background(), testr.New(t))
	vg, loops := setupVG(ctx, t, 2)

	const pvTag = "topolvm-test-pv"
	if out, err := exec.Command("pvchange", "--addtag", pvTag, loops[1]).CombinedOutput(); err != nil {
		t.Fatalf("failed to add tag to PV: %v, output: %s", err, out)
	}

	t.Run("create volume on a PV specified by a device path", func(t *testing.T) {
		err := vg.CreateVolume(ctx, "path", 1<<30, nil, 0, "", nil, []string{loops[0]})
		if err != nil {
			t.Fatal(err)
		}
		devices := lvDevices(t, vg.Name()+"/path")
		if len(devices) != 1 || devices[0] != loops[0] {
			t.Fatalf("expected the volume to be allocated only on %s, got %v", loops[0], devices)
		}
	})

	t.Run("create volume on a PV specified by a tag, and resize stays on it with --alloc=cling", func(t *testing.T) {
		err := vg.CreateVolume(ctx, "tag", 1<<30, nil, 0, "", []string{"--alloc=cling"}, []string{"@" + pvTag})
		if err != nil {
			t.Fatal(err)
		}
		devices := lvDevices(t, vg.Name()+"/tag")
		if len(devices) != 1 || devices[0] != loops[1] {
			t.Fatalf("expected the volume to be allocated only on %s, got %v", loops[1], devices)
		}

		lv, err := vg.FindVolume(ctx, "tag")
		if err != nil {
			t.Fatal(err)
		}
		if err := lv.Resize(ctx, 2<<30); err != nil {
			t.Fatal(err)
		}
		devices = lvDevices(t, vg.Name()+"/tag")
		if len(devices) != 1 || devices[0] != loops[1] {
			t.Fatalf("expected the resized volume to be allocated only on %s, got %v", loops[1], devices)
		}

		// The VG still has free space on the other PV, but the tagged PV does not have enough space.
		if err := lv.Resize(ctx, 5<<30); err == nil {
			t.Fatal("expected resize beyond the capacity of the tagged PV to fail")
		}
	})
}

func TestThinPool_CreateVolumeWithPhysicalVolumes(t *testing.T) {
	ctx := ctrl.LoggerInto(context.Background(), testr.New(t))
	vg, loops := setupVG(ctx, t, 1)

	pool, err := vg.CreatePool(ctx, "pool", 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.CreateVolume(ctx, "test1", 1<<30, nil, 0, "", nil, []string{loops[0]})
	if !errors.Is(err, ErrPhysicalVolumesNotSupported) {
		t.Fatalf("expected error to be %v, got %v", ErrPhysicalVolumesNotSupported, err)
	}
}

// lvDevices returns the PVs where the LV is allocated.
func lvDevices(t *testing.T, fullName string) []string {
	t.Helper()
	out, err := exec.Command("lvs", "--noheadings", "--segments", "-o", "devices", fullName).Output()
	if err != nil {
		t.Fatalf("failed to get devices of %s: %v", fullName, err)
	}
	seen := make(map[string]bool)
	var devices []string
	for field := range strings.FieldsSeq(strings.ReplaceAll(string(out), ",", " ")) {
		// each device is printed as "/dev/loopN(extent)"
		dev, _, _ := strings.Cut(field, "(")
		if !seen[dev] {
			seen[dev] = true
			devices = append(devices, dev)
		}
	}
	return devices
}

func TestLogicalVolume_IsThin(t *testing.T) {
	ctx := ctrl.LoggerInto(context.Background(), testr.New(t))
	vg, loops := setupVG(ctx, t, 1)

	t.Run("A cached volume should not classified as thin volume.", func(t *testing.T) {
		// create cached LV
		err := vg.CreateVolume(ctx, "test1", uint64(topolvm.MinimumSectorSize), []string{"tag"}, 0, "", []string{"--type", "writecache", "--cachesize", "10M", "--cachedevice", loops[0]}, nil)
		if err != nil {
			t.Fatal(err)
		}
		vol, err := vg.FindVolume(ctx, "test1")
		if err != nil {
			t.Fatal(err)
		}
		if vol.IsThin() {
			t.Fatal("Expected test1 to not be thin (eval lv_attr instead of pool)")
		}
		if vol.attr[0] != byte(VolumeTypeCached) {
			t.Fatal("Created a LV but without writecache?")
		}
	})
}

func setupVG(ctx context.Context, t *testing.T, pvCount int) (*VolumeGroup, []string) {
	testutils.RequireRoot(t)

	vgName := t.Name()

	var loops []string
	var files []string
	for i := 0; i < pvCount; i++ {
		file := path.Join(t.TempDir(), vgName+strconv.Itoa(i))
		loop, err := testutils.MakeLoopbackDevice(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		loops = append(loops, loop)
		files = append(files, file)
	}

	err := testutils.MakeLoopbackVG(ctx, vgName, loops...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = testutils.CleanLoopbackVG(vgName, loops, files) })

	vg, err := FindVolumeGroup(ctx, vgName)
	if err != nil {
		t.Fatal(err)
	}

	return vg, loops
}
