package app

import (
	"context"
	"os"

	"github.com/topolvm/topolvm"
	lvmdTypes "github.com/topolvm/topolvm/pkg/lvmd/types"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"
)

// Config represents configuration parameters for lvmd
type Config struct {
	// SocketName is Unix domain socket name
	SocketName string `json:"socket-name"`
	// DeviceClasses is
	DeviceClasses []*lvmdTypes.DeviceClass `json:"device-classes"`
	// LvcreateOptionClasses are classes that define options for the lvcreate command
	LvcreateOptionClasses []*lvmdTypes.LvcreateOptionClass `json:"lvcreate-option-classes"`
	// LVMCommandPrefix is a list of strings necessary to run a LVM command.
	// For example, if it's X, `/sbin/lvm lvcreate ...` will be run as `X /sbin/lvm lvcreate ...`.
	LVMCommandPrefix []string `json:"lvm-command-prefix"`
	// LVMCommandWarningThreshold is how long an LVM command that changes LVM
	// state may run before a warning is logged. The warning is repeated at the
	// same interval until the command finishes. 0s disables it. If it is not
	// set, the threshold is 5 minutes.
	LVMCommandWarningThreshold *metav1.Duration `json:"lvm-command-warning-threshold"`
}

var config = &Config{
	SocketName: topolvm.DefaultLVMdSocket,
}

func loadConfFile(ctx context.Context, cfgFilePath string) error {
	b, err := os.ReadFile(cfgFilePath)
	if err != nil {
		return err
	}
	err = yaml.Unmarshal(b, config)
	if err != nil {
		return err
	}
	log.FromContext(ctx).Info("configuration file loaded",
		"device_classes", config.DeviceClasses,
		"socket_name", config.SocketName,
		"file_name", cfgFilePath,
	)
	return nil
}
