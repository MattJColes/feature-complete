package cli

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/MattJColes/feature-complete/internal/host/config"
	"github.com/MattJColes/feature-complete/internal/host/forge"
	"github.com/MattJColes/feature-complete/internal/host/github"
)

func developerToken() string {
	if token := os.Getenv("GH_TOKEN"); token != "" {
		return token
	}
	return os.Getenv("GITHUB_TOKEN")
}

func locator(ctx context.Context, raw string) (forge.PRLocator, error) {
	if _, err := strconv.Atoi(raw); err == nil {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, "git", "config", "--get", "remote.origin.url").Output()
		if err != nil {
			return forge.PRLocator{}, fmt.Errorf("--pr needs a GitHub origin or a full URL: %w", err)
		}
		origin := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(string(output)), "/"), ".git")
		for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/", "https://github.com/"} {
			if repo, ok := strings.CutPrefix(origin, prefix); ok && strings.Count(repo, "/") == 1 && !strings.ContainsAny(repo, "?#") {
				return forge.ParsePRURL("https://github.com/" + repo + "/pull/" + raw)
			}
		}
		return forge.PRLocator{}, fmt.Errorf("--pr needs a GitHub origin or a full URL")
	}
	return forge.ParsePRURL(raw)
}

func (r *run) remote(ctx context.Context) error {
	loc, err := locator(ctx, r.o.pr)
	if err != nil {
		return err
	}
	gw, err := github.New(loc, github.Options{Token: developerToken()})
	if err != nil {
		return fmt.Errorf("--pr requires GH_TOKEN or GITHUB_TOKEN and a GitHub pull request: %w", err)
	}
	r.pr, err = gw.PRContext(ctx)
	if err != nil {
		return err
	}
	r.marker = gw
	r.key, err = forge.PRRunKey(*r.pr.Forge, r.pr.Head.SHA)
	if r.o.post {
		r.poster = gw
	}
	return err
}

// Fetch only the two API-resolved commits. Neither a PR branch name nor a
// fork URL is used as a git argument. Credentials never go into .git/config.
func (r *run) fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "git", "init", "--quiet", "--bare", r.repo).Run(); err != nil { //nolint:gosec // absolute directory created by MkdirTemp
		return fmt.Errorf("init pull request repository: %w", err)
	}
	remote := "https://github.com/" + r.pr.Forge.Repo + ".git"
	cmd := exec.CommandContext(ctx, "git", "-C", r.repo, "-c", "http.followRedirects=false", "-c", "credential.helper=", "fetch", "--no-tags", "--depth=1", remote, r.pr.Base.SHA, r.pr.Head.SHA) //nolint:gosec // fixed GitHub origin, validated repository name and full commit hashes
	auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + developerToken()))
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+auth)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("fetch pull request commits from GitHub: %w", err)
	}
	return nil
}

// A remote repository must not decide where a local API key is sent. The
// provider is compared when the user config names one, even when the
// manifest names no endpoint: a remote must not pick a different provider's
// key either.
func checkEndpoint(user []byte, settings *config.Settings) error {
	endpoint, _, _ := settings.Get("model.api_base")
	local, err := config.Resolve(user, nil, nil)
	if err != nil {
		return err
	}
	trusted, _, _ := local.Get("model.api_base")
	if endpoint != "" && endpoint != trusted {
		return fmt.Errorf("--pr requires model.api_base to match your local user configuration")
	}
	provider, _, hasProvider := local.Get("model.provider")
	requested, _, _ := settings.Get("model.provider")
	if hasProvider && provider != "" && provider != requested {
		return fmt.Errorf("--pr requires model.provider to match your local user configuration")
	}
	return nil
}
