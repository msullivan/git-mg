package main

import (
	"net/url"
	"strings"

	"github.com/msolo/git-mg/gitapi"
	"github.com/pkg/errors"
)

type config struct {
	// sshControlPath is used to explicitly set the control socket for our usage.
	sshControlPath     string
	gitLocalPath       string
	gitRemotePath      string
	rsyncLocalPath     string
	rsyncRemotePath    string
	fsmonitorLocalPath string
	excludePaths       []string
	remoteName         string
	remoteURL          string
	remote             remoteInfo
	gitConfig          gitapi.GitConfig
}

// remoteInfo holds the parsed components of a remote URL.
type remoteInfo struct {
	addr string // SSH address: "user@host" or "host"
	port string // SSH port, or "" for default
	dir  string // path on the remote
}

// parseRemoteURL parses both ssh:// URLs and SCP-style [user@]host:path URLs.
func parseRemoteURL(rawURL string) (remoteInfo, error) {
	if strings.HasPrefix(rawURL, "ssh://") {
		u, err := url.Parse(rawURL)
		if err != nil {
			return remoteInfo{}, errors.Errorf("invalid ssh URL %q: %s", rawURL, err)
		}
		addr := u.Hostname()
		if u.User != nil {
			addr = u.User.Username() + "@" + addr
		}
		dir := u.Path
		if dir == "" {
			return remoteInfo{}, errors.Errorf("invalid ssh URL %q: missing path", rawURL)
		}
		return remoteInfo{
			addr: addr,
			port: u.Port(),
			dir:  dir,
		}, nil
	}
	// SCP-style: [user@]host:path
	parts := strings.SplitN(rawURL, ":", 2)
	if len(parts) != 2 {
		return remoteInfo{}, errors.Errorf("invalid remote URL %q: expected [user@]host:path or ssh://[user@]host[:port]/path", rawURL)
	}
	return remoteInfo{
		addr: parts[0],
		dir:  parts[1],
	}, nil
}

func (cfg config) remoteSSHAddr() string {
	return cfg.remote.addr
}

func (cfg config) remoteDir() string {
	return cfg.remote.dir
}

func (cfg config) remotePort() string {
	return cfg.remote.port
}

// rsyncRemoteURL returns the remote in rsync-compatible [user@]host:path form.
func (cfg config) rsyncRemoteURL() string {
	return cfg.remote.addr + ":" + cfg.remote.dir
}

func (cfg config) fsmonitorEnabled() bool {
	return cfg.fsmonitorLocalPath != ""
}

var defaultConfig = config{
	// ssh -G <host> | awk '/^controlpath/{print $2}'
	sshControlPath:  "/tmp/ssh_mux_%h_%p_%r",
	gitRemotePath:   "git",
	gitLocalPath:    "git",
	rsyncRemotePath: "rsync",
	rsyncLocalPath:  "rsync", // Assume a satisfactory rsync is in the path.
	remoteName:      "sync",
}

func readConfigFromGit(remoteName string) (*config, error) {
	wd := gitapi.NewGitWorkdir()
	gitConfig, err := wd.GitConfig()
	if err != nil {
		return nil, err
	}
	cfg := defaultConfig
	cfg.gitConfig = gitConfig

	if remoteName == "" {
		remoteName = gitConfig.Get("sync.remotename")
	}
	if remoteName != "" {
		cfg.remoteName = remoteName
	}

	if excludePaths := gitConfig.Get("sync.excludepaths"); excludePaths != "" {
		cfg.excludePaths = strings.Split(strings.TrimSpace(excludePaths), ":")
	}

	if rpath := gitConfig.Get("sync.rsyncremotepath"); rpath != "" {
		cfg.rsyncRemotePath = rpath
	}

	remoteURLKey := "remote." + cfg.remoteName + ".url"
	cfg.remoteURL = strings.TrimSpace(gitConfig.Get(remoteURLKey))
	if cfg.remoteURL == "" {
		return nil, errors.Errorf("no url specified for remote name %q %#v", cfg.remoteName, gitConfig)
	}
	cfg.remote, err = parseRemoteURL(cfg.remoteURL)
	if err != nil {
		return nil, err
	}

	cfg.fsmonitorLocalPath = gitConfig.Get("core.fsmonitor")

	return &cfg, nil
}
