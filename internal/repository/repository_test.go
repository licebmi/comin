package repository

import (
	"os"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/nlewo/comin/internal/prometheus"
	"github.com/nlewo/comin/internal/types"
	pb "github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	var err error
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	_, _ = initRemoteRepostiory(r1Dir, true)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	assert.Equal(t, "r1", r.RepositoryStatus.Remotes[0].Name)
}

func TestNewGpg(t *testing.T) {
	gitConfig := types.GitConfig{
		Path:              t.TempDir(),
		GpgPublicKeyPaths: []string{"./fail.public", "./test.public"},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	assert.Equal(t, 2, len(r.gpgPubliKeys))

	gitConfig = types.GitConfig{
		Path:              t.TempDir(),
		GpgPublicKeyPaths: []string{"./fail.public", "./test.public", "./invalid.public"},
	}
	_, err = New(gitConfig, nil, prometheus.New())
	assert.ErrorContains(t, err, "failed to read the GPG public key")
}

func TestNewSSHAllowedSigners(t *testing.T) {
	dir := t.TempDir()
	allowedSignersPath := dir + "/allowed_signers"
	assert.Nil(t, os.WriteFile(allowedSignersPath, []byte(""), 0644))

	gitConfig := types.GitConfig{
		Path:                  t.TempDir(),
		SshAllowedSignersPath: allowedSignersPath,
	}
	_, err := New(gitConfig, nil, prometheus.New())
	assert.ErrorContains(t, err, "failed to read the SSH allowed signers file")

	assert.Nil(t, os.WriteFile(allowedSignersPath, []byte("ssh@example.com "+testSSHPublicKey), 0644))
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	assert.NotEmpty(t, r.sshAllowedSigners)
}

func TestPreferMain(t *testing.T) {
	var err error
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(r1Dir, true)
	cMain := HeadCommitId(r1)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	// r1/main: c1 - c2 - *c3
	// r1/testing: c1 - c2 - c3
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3 - *c4
	c4, _ := commitFile(r1, r1Dir, "testing", "file-4")
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - *c4
	// r1/testing: c1 - c2 - c3 - c4
	c4, _ = commitFile(r1, r1Dir, "main", "file-4")
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)
}

func TestMainCommitId(t *testing.T) {
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(r1Dir, true)
	cMain := HeadCommitId(r1)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, &pb.Git{MainCommitId: cMain, MainRemoteName: "r1", MainBranchName: "main"}, prometheus.New())

	// r1/main: c1 - c2 - c3 - c4
	// r1/testing: c1 - c2 - c3 - c4 - c5
	c4, _ := commitFile(r1, r1Dir, "main", "file-4")
	_, _ = commitFile(r1, r1Dir, "testing", "file-4")
	c5, _ := commitFile(r1, r1Dir, "testing", "file-5")
	r.Fetch([]string{"r1"})
	_ = r.Update()
	assert.Equal(t, c4, r.RepositoryStatus.MainCommitId)
	assert.Equal(t, c5, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)
}

func TestContinueIfHardReset(t *testing.T) {
	r1Dir := t.TempDir()
	r2Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	_, _ = initRemoteRepostiory(r1Dir, true)
	r2, _ := initRemoteRepostiory(r2Dir, true)
	cMain := HeadCommitId(r2)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
			types.Remote{
				Name: "r2",
				URL:  r2Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, &pb.Git{MainCommitId: cMain, MainRemoteName: "r2", MainBranchName: "main"}, prometheus.New())

	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()

	// r1/main: c1 - c2 - ^c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3
	// r2/testing: c1 - c2 - c3 - *c4
	c4, _ := commitFile(r2, r2Dir, "testing", "file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3 - *c4
	// r2/testing: c1 - c2 - c3 - ^c4
	c4, _ = commitFile(r2, r2Dir, "main", "file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.MainBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.MainRemoteName)
}

func TestMultipleRemote(t *testing.T) {
	var err error
	r1Dir := t.TempDir()
	r2Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(r1Dir, true)
	r2, err := initRemoteRepostiory(r2Dir, true)
	assert.Nil(t, err)

	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
			types.Remote{
				Name: "r2",
				URL:  r2Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	// r1/main: c1 - c2 - *c3
	// r2/main: c1 - c2 - c3
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(r1), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - *c4
	// r2/main: c1 - c2 - c3
	newCommitId, err := commitFile(r1, r1Dir, "main", "file-4")
	assert.Nil(t, err)
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - c4
	// r2/main: c1 - c2 - c3 - c4 - *c5
	_, _ = commitFile(r2, r2Dir, "main", "file-4")
	newCommitId, err = commitFile(r2, r2Dir, "main", "file-5")
	assert.Nil(t, err)
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - c4 - *c5
	// r2/main: c1 - c2 - c3 - c4 - c5
	newCommitId, err = commitFile(r1, r1Dir, "main", "file-5")
	assert.Nil(t, err)
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/testing: c1 - c2 - c3 - c4 - c5 - c6 - *c7
	c6, _ := commitFile(r1, r1Dir, "main", "file-6")
	_, _ = commitFile(r2, r2Dir, "main", "file-6")
	_, _ = commitFile(r2, r2Dir, "testing", "file-4")
	_, _ = commitFile(r2, r2Dir, "testing", "file-5")
	_, _ = commitFile(r2, r2Dir, "testing", "file-6")
	c7, _ := commitFile(r2, r2Dir, "testing", "file-7")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c6, r.RepositoryStatus.MainCommitId)
	assert.Equal(t, c7, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/testing: c1 - c2 - c3 - c4 - c5 - c6 - *c7
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c7, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)

	// TODO we should return the main commit ID in order to store it in the state
	// r1/main: c1 - c2 - c3 - c4 - c5 - c6 - *c8
	// r2/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/testing: c1 - c2 - c3 - c4 - c5 - c6 - c7
	c8, _ := commitFile(r1, r1Dir, "main", "file-8")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c8, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// Only fetch r2 remote
	// r1/main: c1 - c2 - c3 - c4 - c5 - c6 - *c8 - c9
	// r2/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/testing: c1 - c2 - c3 - c4 - c5 - c6 - c7
	c9, _ := commitFile(r1, r1Dir, "main", "file-9")
	r.Fetch([]string{"r2"})
	_ = r.Update()
	assert.Equal(t, c8, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	assert.Equal(t, "r1", r.RepositoryStatus.Remotes[0].Name)
	assert.Equal(t, "r2", r.RepositoryStatus.Remotes[1].Name)

	// Fetch the r1 remote
	// r1/main: c1 - c2 - c3 - c4 - c5 - c6 - c8 - *c9
	// r2/main: c1 - c2 - c3 - c4 - c5 - c6
	// r2/testing: c1 - c2 - c3 - c4 - c5 - c6 - c7
	r.Fetch([]string{"r1"})
	_ = r.Update()
	assert.Equal(t, c9, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)
}

func TestTestingSwitch(t *testing.T) {
	r1Dir := t.TempDir()
	r2Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	_, _ = initRemoteRepostiory(r1Dir, true)
	r2, _ := initRemoteRepostiory(r2Dir, true)
	cMain := HeadCommitId(r2)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
			types.Remote{
				Name: "r2",
				URL:  r2Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	// r1/main: c1 - c2 - *c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3
	// r2/testing: c1 - c2 - c3
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3
	// r2/testing: c1 - c2 - c3 - *c4
	c4, _ := commitFile(r2, r2Dir, "testing", "file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3
	// r2/testing: c1 - c2 - c3 - *c4
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3
	// r2/main: c1 - c2 - c3 - *c4
	// r2/testing: c1 - c2 - c3 - c4
	_, _ = commitFile(r2, r2Dir, "main", "file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r2", r.RepositoryStatus.SelectedRemoteName)
}

func TestWithoutTesting(t *testing.T) {
	var err error
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, err := initRemoteRepostiory(r1Dir, false)
	assert.Nil(t, err)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	r.Fetch([]string{"r1"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(r1), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)
}

func TestRepositoryUpdateMain(t *testing.T) {
	remoteRepositoryDir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	remoteRepository, err := initRemoteRepostiory(remoteRepositoryDir, true)
	assert.Nil(t, err)

	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "origin",
				URL:  remoteRepositoryDir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	// The remote repository is initially checkouted
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(remoteRepository), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// Without any new remote commits, the local repository is not updated
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(remoteRepository), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// A new commit is pushed to the remote repository: the local
	// repository is updated
	newCommitId, _ := commitFile(remoteRepository, remoteRepositoryDir, "main", "file-4")
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// A commit is pushed to the testing branch which is currently
	// behind the main branch: the repository is not updated
	_, _ = commitFile(remoteRepository, remoteRepositoryDir, "testing", "file-5")
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)
}

func TestRepositoryUpdateHardResetMain(t *testing.T) {
	remoteRepositoryDir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	remoteRepository, err := initRemoteRepostiory(remoteRepositoryDir, true)
	assert.Nil(t, err)

	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "origin",
				URL:  remoteRepositoryDir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	// The remote repository is initially checkouted
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(remoteRepository), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// Two commits are added to get a previous commit hash in
	// order to reset it.
	previousHash, _ := commitFile(remoteRepository, remoteRepositoryDir, "main", "file-4")
	newCommitId, _ := commitFile(remoteRepository, remoteRepositoryDir, "main", "file-5")

	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// The last commit of the main branch is removed.
	// FIXME: ideally we should provide a message saying no valid main branch has been found
	ref := plumbing.NewHashReference("refs/heads/main", plumbing.NewHash(previousHash))
	err = remoteRepository.Storer.SetReference(ref)
	if err != nil {
		return
	}
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, newCommitId, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)
	// The branch has been rewound to an ancestor of the deployed commit.
	assert.Contains(t, r.RepositoryStatus.Remotes[0].Main.ErrorMsg, "this branch is behind the deployed commit")
}

func TestRepositoryUpdateTesting(t *testing.T) {
	remoteRepositoryDir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	remoteRepository, err := initRemoteRepostiory(remoteRepositoryDir, true)
	assert.Nil(t, err)

	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "origin",
				URL:  remoteRepositoryDir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	// The remote repository is initially checkouted on main
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, HeadCommitId(remoteRepository), r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// A new commit is pushed to the testing branch remote repository: the local
	// repository is updated
	commitId4, _ := commitFile(remoteRepository, remoteRepositoryDir, "testing", "file-4")
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, commitId4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// A new commit is pushed to the testing branch remote repository: the local
	// repository is updated
	commitId5, _ := commitFile(remoteRepository, remoteRepositoryDir, "testing", "file-5")
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, commitId5, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)

	// The main branch is rebased on top of testing: we switch
	// back the the main branch
	testingHeadRef, _ := remoteRepository.Reference(
		plumbing.ReferenceName("refs/heads/testing"),
		true)
	ref := plumbing.NewHashReference("refs/heads/main", testingHeadRef.Hash())
	err = remoteRepository.Storer.SetReference(ref)
	if err != nil {
		return
	}
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, commitId5, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "origin", r.RepositoryStatus.SelectedRemoteName)
}

// The Nix Git fetcher resolves the HEAD of the local repository to pick the
// ref it fetches the selected commit from, so HEAD must resolve to the
// selected commit, for both main and testing commits.
func TestSelectedRefFollowsSelectedCommit(t *testing.T) {
	remoteRepositoryDir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	remoteRepository, err := initRemoteRepostiory(remoteRepositoryDir, true)
	assert.Nil(t, err)

	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			types.Remote{
				Name: "origin",
				URL:  remoteRepositoryDir,
				Branches: types.Branches{
					Main:    types.Branch{Name: "main"},
					Testing: types.Branch{Name: "testing"},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)

	assertHeadIsSelectedCommit := func() {
		t.Helper()
		head, err := r.Repository.Head()
		assert.Nil(t, err)
		assert.Equal(t, selectedRefName, head.Name())
		assert.Equal(t, r.RepositoryStatus.SelectedCommitId, head.Hash().String())
	}

	r.Fetch([]string{"origin"})
	_ = r.Update()
	assertHeadIsSelectedCommit()

	// A testing commit is selected: HEAD must follow it, a ref on the
	// main branch doesn't contain it.
	_, _ = commitFile(remoteRepository, remoteRepositoryDir, "testing", "file-4")
	r.Fetch([]string{"origin"})
	_ = r.Update()
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assertHeadIsSelectedCommit()
}

func TestTestingHardReset(t *testing.T) {
	var err error
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(r1Dir, true)
	cMain := HeadCommitId(r1)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
					Testing: types.Branch{
						Name: "testing",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	// r1/main: c1 - c2 - *c3
	// r1/testing: c1 - c2 - c3
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - c3
	// r1/testing: c1 - c2 - c3 - *c4
	c4, _ := commitFile(r1, r1Dir, "testing", "file-4")
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, c4, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "testing", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1/main: c1 - c2 - *c3
	// r1/testing: c1 - c2 - c3
	ref := plumbing.NewHashReference("refs/heads/testing", plumbing.NewHash(cMain))
	_ = r1.Storer.SetReference(ref)
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.Equal(t, "main", r.RepositoryStatus.SelectedBranchName)
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)
}

// TestMainHardResetIsPerRemote reproduces the false "hard reset" a remote
// used to get flagged with when a DIFFERENT remote's main commit was the
// one currently selected. r1 gets selected as main; r2's own main branch
// then legitimately advances on top of its own history (which shares no
// ancestry with r1's unique commit) — that must not be reported as a hard
// reset on r2, even though r2's new head isn't ahead of the globally
// selected main and so isn't promoted either.
func TestMainHardResetIsPerRemote(t *testing.T) {
	r1Dir := t.TempDir()
	r2Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(r1Dir, true)
	r2, _ := initRemoteRepostiory(r2Dir, true)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main:    types.Branch{Name: "main"},
					Testing: types.Branch{Name: "testing"},
				},
				Timeout: 30,
			},
			{
				Name: "r2",
				URL:  r2Dir,
				Branches: types.Branches{
					Main:    types.Branch{Name: "main"},
					Testing: types.Branch{Name: "testing"},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	// r1/main and r2/main start identical (c1-c2-c3); r1 wins the tie
	// and becomes the selected/pinned main commit.
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, "r1", r.RepositoryStatus.SelectedRemoteName)

	// r1's main gets a commit unique to r1 and becomes the pinned main.
	c4r1, _ := commitFile(r1, r1Dir, "main", "r1-only-file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, c4r1, r.RepositoryStatus.MainCommitId)
	assert.Equal(t, "r1", r.RepositoryStatus.MainRemoteName)

	// r2's own main legitimately advances on top of ITS OWN previous
	// head, with a commit that shares no ancestry with r1's pinned
	// commit. This must not be flagged as a hard reset on r2.
	_, _ = commitFile(r2, r2Dir, "main", "r2-only-file-4")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, "", GetRemote(r.RepositoryStatus, "r2").Main.ErrorMsg)
	// r2's commit isn't on top of the currently pinned main (r1's), so
	// it correctly isn't promoted either.
	assert.Equal(t, "r1", r.RepositoryStatus.MainRemoteName)
}

// TestMainHardResetStillCaughtPerRemote guards against an overly-lazy fix:
// scoping the hard-reset baseline per remote must not disable the check.
// A genuine rewrite of a remote's OWN main branch must still be caught.
func TestMainHardResetStillCaughtPerRemote(t *testing.T) {
	r1Dir := t.TempDir()
	r2Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	_, _ = initRemoteRepostiory(r1Dir, true)
	r2, _ := initRemoteRepostiory(r2Dir, true)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  r1Dir,
				Branches: types.Branches{
					Main:    types.Branch{Name: "main"},
					Testing: types.Branch{Name: "testing"},
				},
				Timeout: 30,
			},
			{
				Name: "r2",
				URL:  r2Dir,
				Branches: types.Branches{
					Main:    types.Branch{Name: "main"},
					Testing: types.Branch{Name: "testing"},
				},
				Timeout: 30,
			},
		},
	}
	r, _ := New(gitConfig, nil, prometheus.New())

	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()

	previousHash, _ := commitFile(r2, r2Dir, "main", "r2-file-4")
	_, _ = commitFile(r2, r2Dir, "main", "r2-file-5")
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	assert.Equal(t, "", GetRemote(r.RepositoryStatus, "r2").Main.ErrorMsg)

	// r2's own main branch is force-pushed back to a previous commit.
	ref := plumbing.NewHashReference("refs/heads/main", plumbing.NewHash(previousHash))
	_ = r2.Storer.SetReference(ref)
	r.Fetch([]string{"r1", "r2"})
	_ = r.Update()
	// A rewind makes the new head an ancestor of the one previously seen,
	// which hasNotBeenHardReset reports as "behind": ancestry alone cannot
	// tell a rewound branch from a remote that simply lags. Either way the
	// remote is refused, which is what this test is about.
	assert.Contains(t, GetRemote(r.RepositoryStatus, "r2").Main.ErrorMsg, "this branch is behind the deployed commit")
	assert.Equal(t, "", GetRemote(r.RepositoryStatus, "r1").Main.ErrorMsg)
}

func TestFetchSshBadKeyPath(t *testing.T) {
	r1Dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	_, _ = initRemoteRepostiory(r1Dir, true)
	gitConfig := types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{{
			Name: "r1",
			URL:  r1Dir,
			Auth: types.Auth{
				SshDeployKeyPath: "/nonexistent/key",
				Username:         "git",
			},
			Branches: types.Branches{Main: types.Branch{Name: "main"}},
			Timeout:  30,
		}},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"r1"})
	assert.NotEmpty(t, r.RepositoryStatus.Remotes[0].FetchErrorMsg)
}

func TestUpdateGpg(t *testing.T) {
	dir := t.TempDir()
	cominRepositoryDir := t.TempDir()
	r1, _ := initRemoteRepostiory(dir, true)

	f, _ := os.Open("./test.private")
	entityList, _ := openpgp.ReadArmoredKeyRing(f)
	entity := entityList[0]
	_, _ = commitFileAndSign(r1, dir, "main", "file-1", entity)
	cMain := HeadCommitId(r1)

	gitConfig := types.GitConfig{
		Path:              cominRepositoryDir,
		GpgPublicKeyPaths: []string{"./test.public", "./fail.public"},
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.True(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "test <test@comin.space>", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.True(t, r.RepositoryStatus.SelectedCommitShouldBeSigned.GetValue())

	_, _ = commitFile(r1, dir, "main", "file-2")
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, HeadCommitId(r1), r.RepositoryStatus.SelectedCommitId)
	assert.False(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.True(t, r.RepositoryStatus.SelectedCommitShouldBeSigned.GetValue())

	// No GPG keys available so commits don't need to be signed
	gitConfig = types.GitConfig{
		Path: cominRepositoryDir,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err = New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.False(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.False(t, r.RepositoryStatus.SelectedCommitShouldBeSigned.GetValue())
}

func TestUpdateSSHSigning(t *testing.T) {
	dir, allowedSignersPath, cMain := initSSHSignedRemoteRepository(t)
	cominRepositoryDir := t.TempDir()

	gitConfig := types.GitConfig{
		Path:                  cominRepositoryDir,
		SshAllowedSignersPath: allowedSignersPath,
		Remotes: []types.Remote{
			{
				Name: "r1",
				URL:  dir,
				Branches: types.Branches{
					Main: types.Branch{
						Name: "main",
					},
				},
				Timeout: 30,
			},
		},
	}
	r, err := New(gitConfig, nil, prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"r1"})
	err = r.Update()
	assert.Nil(t, err)
	assert.Equal(t, cMain, r.RepositoryStatus.SelectedCommitId)
	assert.True(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "ssh@example.com", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.True(t, r.RepositoryStatus.SelectedCommitShouldBeSigned.GetValue())
}
