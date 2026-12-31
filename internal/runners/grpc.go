package runners

import (
	"context"
	"net"
	"os"

	"google.golang.org/grpc"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

type gRPCServerRunner struct {
	srv             *grpc.Server
	sockFile        string
	leaderElection  bool
	sidecarGID      int
	registrationDir string
}

var _ manager.LeaderElectionRunnable = gRPCServerRunner{}

// NewGRPCRunner creates controller-runtime's manager.Runnable for a gRPC server.
// The server will listen on UNIX domain socket at sockFile.
// If leaderElection is true, the server will run only when it is elected as leader.
// If sidecarGID is not 0, that group can connect to the socket and write to registrationDir,
// where node-driver-registrar creates its own socket. An empty registrationDir is skipped.
func NewGRPCRunner(srv *grpc.Server, sockFile string, leaderElection bool, sidecarGID int, registrationDir string) manager.Runnable {
	return gRPCServerRunner{srv, sockFile, leaderElection, sidecarGID, registrationDir}
}

// Start implements controller-runtime's manager.Runnable.
func (r gRPCServerRunner) Start(ctx context.Context) error {
	err := os.Remove(r.sockFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// node-driver-registrar creates its socket once it can connect to this one,
	// so its directory has to be ready first.
	if r.sidecarGID != 0 && r.registrationDir != "" {
		if err := shareWithGroup(r.registrationDir, r.sidecarGID, 0770); err != nil {
			return err
		}
	}
	lis, err := net.Listen("unix", r.sockFile)
	if err != nil {
		return err
	}
	if r.sidecarGID != 0 {
		if err := shareWithGroup(r.sockFile, r.sidecarGID, 0660); err != nil {
			_ = lis.Close()
			return err
		}
	}

	go func() {
		<-ctx.Done()
		r.srv.GracefulStop()
	}()

	return r.srv.Serve(lis)
}

// NeedLeaderElection implements controller-runtime's manager.LeaderElectionRunnable.
func (r gRPCServerRunner) NeedLeaderElection() bool {
	return r.leaderElection
}

// shareWithGroup gives path to group gid with the given mode and keeps its owner.
func shareWithGroup(path string, gid int, mode os.FileMode) error {
	if err := os.Chown(path, -1, gid); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
