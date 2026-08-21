package repository

import (
	pb "github.com/nlewo/comin/pkg/protobuf"
	"github.com/nlewo/comin/internal/types"
)

// NewRepositoryStatus builds the initial RepositoryStatus. mainRemoteName
// and mainBranchName identify which remote/branch mainCommitId was last
// selected from (typically the last deployed generation): only that
// remote's Main.OnTopOf is seeded with mainCommitId, so the per-remote
// hard-reset check has a real baseline to resume from after a restart
// without foisting a foreign commit onto every other remote.
func NewRepositoryStatus(config types.GitConfig, mainCommitId, mainRemoteName, mainBranchName string) *pb.RepositoryStatus {
	r := &pb.RepositoryStatus{
		MainCommitId: mainCommitId,
	}
	r.Remotes = make([]*pb.Remote, len(config.Remotes))
	for i, remote := range config.Remotes {
		var onTopOf string
		if remote.Name == mainRemoteName && remote.Branches.Main.Name == mainBranchName {
			onTopOf = mainCommitId
		}
		r.Remotes[i] = &pb.Remote{
			Name: remote.Name,

			Url: remote.URL,
			Main: &pb.Branch{
				Name:    remote.Branches.Main.Name,
				OnTopOf: onTopOf,
			},
			Testing: &pb.Branch{
				Name: remote.Branches.Testing.Name,
			},
		}
	}
	return r
}

// func (r RepositoryStatus) IsTesting() bool {
// 	return r.SelectedBranchIsTesting
// }

func GetRemote(r *pb.RepositoryStatus, remoteName string) *pb.Remote {
	for _, remote := range r.Remotes {
		if remote.Name == remoteName {
			return remote
		}
	}
	return nil
}
