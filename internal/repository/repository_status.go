package repository

import (
	pb "github.com/nlewo/comin/pkg/protobuf"
	"github.com/nlewo/comin/internal/types"
)

// NewGitRepositoryStatus builds the initial GitRepositoryStatus. mainGit is the
// git source of the last deployed generation, or nil when nothing has been
// deployed yet: only the remote/branch that commit was selected from gets its
// Main.OnTopOf seeded, so the per-remote hard-reset check has a real baseline
// to resume from after a restart without foisting a foreign commit onto every
// other remote.
func NewGitRepositoryStatus(config types.GitConfig, mainGit *pb.Git) *pb.GitRepositoryStatus {
	r := &pb.GitRepositoryStatus{
		MainCommitId: mainGit.GetMainCommitId(),
	}
	r.Remotes = make([]*pb.Remote, len(config.Remotes))
	for i, remote := range config.Remotes {
		var onTopOf string
		if remote.Name == mainGit.GetMainRemoteName() && remote.Branches.Main.Name == mainGit.GetMainBranchName() {
			onTopOf = mainGit.GetMainCommitId()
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

// func (r GitRepositoryStatus) IsTesting() bool {
// 	return r.SelectedBranchIsTesting
// }

func GetRemote(r *pb.GitRepositoryStatus, remoteName string) *pb.Remote {
	for _, remote := range r.Remotes {
		if remote.Name == remoteName {
			return remote
		}
	}
	return nil
}
