package forge

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// PRLocator identifies one pull request, including the forge host.
type PRLocator struct {
	Kind, Host, Repo, Scheme string
	Number                   int
}

// ParsePRURL recognises the pull request URL shapes shared with lgtmaybe.
func ParsePRURL(raw string) (PRLocator, error) {
	var loc PRLocator
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return loc, fmt.Errorf("invalid pull request URL")
	}
	loc.Host, loc.Scheme = strings.ToLower(u.Host), u.Scheme
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	for i, s := range parts {
		p, err := url.PathUnescape(s)
		if err != nil || p == "" || p == "." || p == ".." || strings.ContainsAny(p, "/\\\x00\r\n") {
			return loc, fmt.Errorf("invalid project path")
		}
		parts[i] = p
	}
	var number string
	switch {
	case len(parts) >= 4 && parts[2] == "pull":
		if loc.Host != "github.com" && loc.Host != "www.github.com" {
			return loc, fmt.Errorf("GitHub Enterprise Server is not supported")
		}
		loc.Kind = "github"
		number = parts[3]
	case len(parts) >= 4 && parts[2] == "pulls":
		loc.Kind = "gitea"
		number = parts[3]
	case slices.Index(parts, "-") >= 2:
		i := slices.Index(parts, "-")
		if i+2 >= len(parts) || parts[i+1] != "merge_requests" {
			return loc, fmt.Errorf("invalid merge request URL")
		}
		loc.Kind, loc.Repo = "gitlab", strings.Join(parts[:i], "/")
		number = parts[i+2]
	case loc.Host == "dev.azure.com" || strings.HasSuffix(loc.Host, ".visualstudio.com"):
		if loc.Host != "dev.azure.com" {
			parts = append([]string{strings.TrimSuffix(loc.Host, ".visualstudio.com")}, parts...)
		}
		if len(parts) >= 5 && parts[1] == "_git" {
			parts = append([]string{parts[0], parts[2]}, parts[1:]...)
		}
		if len(parts) < 6 || parts[2] != "_git" || parts[4] != "pullrequest" || strings.Contains(parts[0], ".") || parts[0] == "_git" {
			return loc, fmt.Errorf("invalid Azure pull request URL")
		}
		loc.Kind, loc.Repo = "azure-devops", strings.Join([]string{parts[0], parts[1], parts[3]}, "/")
		number = parts[5]
	default:
		return loc, fmt.Errorf("expected a GitHub, GitLab, Gitea or Azure DevOps pull request URL")
	}
	if loc.Repo == "" {
		loc.Repo = strings.Join(parts[:2], "/")
	}
	loc.Number, err = strconv.Atoi(number)
	if err != nil || loc.Number < 1 || strings.HasPrefix(number, "+") {
		return loc, fmt.Errorf("invalid pull request number")
	}
	return loc, nil
}
