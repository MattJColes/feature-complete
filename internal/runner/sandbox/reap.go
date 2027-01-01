package sandbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// composeProjectLabel is the label compose puts on each container, volume
// and image it makes for a project.
const composeProjectLabel = "com.docker.compose.project"

// createdLabel and maxAgeLabel record, in Unix seconds and seconds, when a
// sandbox made a resource and how long its run may keep it. A later Boot
// reads them to find what a killed run left behind.
const (
	createdLabel = "dev.feature-complete.created"
	maxAgeLabel  = "dev.feature-complete.max-age"
)

// DefaultOrphanAge is how long a sandbox's resources may live, when the run
// has no time budget, before a later Boot removes them as orphaned. Three
// hours is a default to tune.
const DefaultOrphanAge = 3 * time.Hour

// minOrphanAge is the least any sandbox is given, so a short budget cannot
// make one run remove another that is still booting. A default to tune.
const minOrphanAge = 30 * time.Minute

// orphanListing is what the reaper reads for each labelled network and
// container: the project, the two labels, Docker's own creation time and
// the owner label.
const orphanListing = `{{.Label "` + labelKey + `"}}|{{.Label "` + createdLabel + `"}}|{{.Label "` + maxAgeLabel + `"}}|{{.CreatedAt}}|{{.Label "` + ownerLabel + `"}}`

// dockerTime is how docker ls prints CreatedAt.
const dockerTime = "2006-01-02 15:04:05.999999999 -0700 MST"

var projectPattern = regexp.MustCompile(`^fc-[a-z0-9]{6,32}$`)

// maxAge is how long this sandbox's resources may live before a later Boot
// treats them as orphaned.
func (s *Sandbox) maxAge() time.Duration {
	age := s.opts.OrphanAge
	if age <= 0 {
		age = DefaultOrphanAge
	}
	return max(age, minOrphanAge)
}

// labels mark a resource as this sandbox's, with when it was made, how
// long it may live and, where it can be read, the process that made it.
func (s *Sandbox) labels() []string {
	l := []string{
		"--label", labelKey + "=" + s.project,
		"--label", createdLabel + "=" + strconv.FormatInt(s.created.Unix(), 10),
		"--label", maxAgeLabel + "=" + strconv.Itoa(int(s.maxAge().Seconds())),
	}
	if s.owner != "" {
		l = append(l, "--label", ownerLabel+"="+s.owner)
	}
	return l
}

// ownerIsGone is ownerGone, or the test's stand-in for it.
func (s *Sandbox) ownerIsGone(owner string) bool {
	if s.gone != nil {
		return s.gone(owner)
	}
	return ownerGone(owner)
}

// orphan is one project the listings found: its newest resource's age,
// the longest max age any of its resources asked for, and the owners its
// resources name.
type orphan struct {
	newest  time.Time
	maxAge  time.Duration
	unknown bool
	owners  []string
	unowned bool
}

// abandoned requires all process owners to have exited or a single
// container owner to have been removed. Uncertain ownership waits for age.
func (s *Sandbox) abandoned(ctx context.Context, o *orphan) bool {
	if o.unowned || len(o.owners) == 0 {
		return false
	}
	for _, owner := range o.owners {
		if id, ok := strings.CutPrefix(owner, containerOwnerPrefix); ok {
			if len(o.owners) != 1 || !containerID.MatchString(id) {
				return false
			}
			// Check after both resource listings. Even a stopped container
			// may restart, so only a successful empty listing proves removal.
			out, err := s.docker.output(ctx, "ps", "-aq", "--no-trunc", "--filter", "id="+id)
			if err != nil {
				fmt.Fprintf(s.opts.Log, "fc-sandbox: check the runner container: %v\n", err)
				return false
			}
			return out == ""
		}
		if !s.ownerIsGone(owner) {
			return false
		}
	}
	return true
}

// reapOrphans removes the sandbox projects a killed run left behind: those
// whose process has exited, and those whose newest resource is older than
// its max age. It never touches a resource without the sandbox label, or a
// project it can neither date nor tie to an exited process. Errors are
// logged, never returned: reaping must not stop a new run.
func (s *Sandbox) reapOrphans(ctx context.Context, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	found := map[string]*orphan{}
	complete := true
	for _, what := range []struct {
		name string
		args []string
	}{
		{"networks", []string{"network", "ls", "--filter", "label=" + labelKey, "--format", orphanListing}},
		{"containers", []string{"ps", "-a", "--filter", "label=" + labelKey, "--format", orphanListing}},
	} {
		out, err := s.docker.output(ctx, what.args...)
		if err != nil {
			fmt.Fprintf(s.opts.Log, "fc-sandbox: list the sandbox %s for orphans: %v\n", what.name, err)
			complete = false
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			s.note(found, line)
		}
	}
	projects := make([]string, 0, len(found))
	for p := range found {
		projects = append(projects, p)
	}
	slices.Sort(projects)
	for _, p := range projects {
		o := found[p]
		age := o.maxAge
		if age == 0 {
			age = s.maxAge()
		}
		switch {
		case complete && s.abandoned(ctx, o):
			s.reap(ctx, p, fmt.Sprintf("sandbox %s left by a run that is no longer running", p))
		case !o.unknown && now.Sub(o.newest) > max(age, minOrphanAge):
			s.reap(ctx, p, fmt.Sprintf("orphaned sandbox %s, last made %s ago", p, now.Sub(o.newest).Round(time.Minute)))
		}
	}
}

// note adds one listing line to found.
func (s *Sandbox) note(found map[string]*orphan, line string) {
	f := strings.Split(strings.TrimSpace(line), "|")
	if !projectPattern.MatchString(f[0]) || f[0] == s.project {
		return
	}
	o := found[f[0]]
	if o == nil {
		o = &orphan{}
		found[f[0]] = o
	}
	if len(f) != 5 {
		o.unowned, o.unknown = true, true
		return
	}
	if f[4] == "" {
		o.unowned = true
	} else if !slices.Contains(o.owners, f[4]) {
		o.owners = append(o.owners, f[4])
	}
	var at time.Time
	if secs, err := strconv.ParseInt(f[1], 10, 64); err == nil {
		at = time.Unix(secs, 0)
	} else if t, err := time.Parse(dockerTime, f[3]); err == nil {
		at = t
	} else {
		o.unknown = true
		return
	}
	if at.After(o.newest) {
		o.newest = at
	}
	if secs, err := strconv.Atoi(f[2]); err == nil {
		o.maxAge = max(o.maxAge, time.Duration(secs)*time.Second)
	}
}

// reap removes project p: its containers, then its build phase's builder,
// then its volumes and images, then its networks, which nothing may still
// be attached to.
func (s *Sandbox) reap(ctx context.Context, p, what string) {
	var errs []error
	fail := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	n := map[string]int{}
	var ctrs []string
	for _, label := range []string{labelKey, composeProjectLabel} {
		got, err := ids(ctx, s.docker, "ps", "-aq", "--filter", "label="+label+"="+p)
		fail(err)
		for _, id := range got {
			if !slices.Contains(ctrs, id) {
				ctrs = append(ctrs, id)
			}
		}
	}
	fail(s.remove(ctx, n, "containers", []string{"rm", "-f", "-v"}, ctrs))
	builder := "buildx_buildkit_" + p + "0"
	got, err := ids(ctx, s.docker, "ps", "-a", "--filter", "name="+builder, "--format", "{{.Names}}")
	fail(err)
	fail(s.remove(ctx, n, "builder", []string{"rm", "-f", "-v"}, exactly(got, builder)))
	vols, err := ids(ctx, s.docker, "volume", "ls", "-q", "--filter", "label="+composeProjectLabel+"="+p)
	fail(err)
	got, err = ids(ctx, s.docker, "volume", "ls", "-q", "--filter", "name="+builder+"_state")
	fail(err)
	vols = append(vols, exactly(got, builder+"_state")...)
	// The gateway's CA volume carries the sandbox label, not compose's.
	got, err = ids(ctx, s.docker, "volume", "ls", "-q", "--filter", "label="+labelKey+"="+p)
	fail(err)
	fail(s.remove(ctx, n, "volumes", []string{"volume", "rm", "-f"}, append(vols, got...)))
	for _, label := range []string{labelKey, composeProjectLabel} {
		count, err := removeImages(ctx, s.docker, label+"="+p)
		fail(err)
		n["images"] += count
	}
	if len(errs) > 0 {
		// The network is how a later boot finds the project, so keep it
		// while anything else failed and a retry can still finish the job.
		fmt.Fprintf(s.opts.Log, "fc-sandbox: keeping the network of %s so a later boot can finish reaping it\n", p)
	} else {
		nets, err := ids(ctx, s.docker, "network", "ls", "-q", "--filter", "label="+labelKey+"="+p)
		fail(err)
		fail(s.remove(ctx, n, "networks", []string{"network", "rm"}, nets))
	}
	fmt.Fprintf(s.opts.Log, "fc-sandbox: removed %s: %d containers, %d builder, %d volumes, %d images, %d networks\n",
		what, n["containers"], n["builder"], n["volumes"], n["images"], n["networks"])
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintf(s.opts.Log, "fc-sandbox: orphaned sandbox %s was not all removed: %v\n", p, err)
	}
}

// remove runs cmd on items, if there are any, and counts them under what.
func (s *Sandbox) remove(ctx context.Context, n map[string]int, what string, cmd, items []string) error {
	if len(items) == 0 {
		return nil
	}
	if _, err := s.docker.output(ctx, append(slices.Clone(cmd), items...)...); err != nil {
		return fmt.Errorf("remove the %s: %w", what, err)
	}
	n[what] += len(items)
	return nil
}

// exactly keeps the names equal to name: docker's name filter matches part
// of a name, and another project's builder can share a prefix.
func exactly(names []string, name string) []string {
	if slices.Contains(names, name) {
		return []string{name}
	}
	return nil
}

// ids lists the IDs or names one docker listing command prints, once each.
func ids(ctx context.Context, d *dockerCLI, args ...string) ([]string, error) {
	out, err := d.output(ctx, args...)
	if err != nil {
		return nil, err
	}
	var got []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" && !slices.Contains(got, line) {
			got = append(got, line)
		}
	}
	return got, nil
}

// removeImages removes every image with label, a key=value pair, and says
// how many there were.
func removeImages(ctx context.Context, d *dockerCLI, label string) (int, error) {
	images, err := ids(ctx, d, "image", "ls", "-q", "--filter", "label="+label)
	if err != nil {
		return 0, fmt.Errorf("list the images labelled %s: %w", label, err)
	}
	if len(images) == 0 {
		return 0, nil
	}
	if _, err := d.output(ctx, append([]string{"image", "rm", "-f"}, images...)...); err != nil {
		return 0, fmt.Errorf("remove the images labelled %s: %w", label, err)
	}
	return len(images), nil
}
