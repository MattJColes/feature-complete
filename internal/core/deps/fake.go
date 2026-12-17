package deps

import (
	"encoding/json"
	"fmt"
	"net"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/MattJColes/feature-complete/internal/contract"
)

// FakesDir is the folder of fake files, relative to the repository root.
const FakesDir = "fc/fakes"

// fakeSuffix ends every fake file's name.
const fakeSuffix = ".yml"

// hostPattern is a lower-case DNS name, as a fake file's name holds it.
var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// FakeFile is one fc/fakes/<host>.yml.
type FakeFile struct {
	// Host is the host the file answers for, from its name.
	Host string `json:"host"`
	// Path is the file's path in the repository, such as
	// fc/fakes/api.stripe.com.yml.
	Path  string `json:"path"`
	Pairs []Pair `json:"pairs"`
}

// Pair is one request and the response that answers it.
type Pair struct {
	Request  Request  `json:"request"`
	Response Response `json:"response"`
}

// Request is what a call must look like for a pair to answer it.
type Request struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Query  map[string]any `json:"query,omitempty"`
	Body   map[string]any `json:"body,omitempty"`
}

// Response is a pair's answer. Body is JSON; BodyText is text. At most one
// is set.
type Response struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       json.RawMessage   `json:"body,omitempty"`
	BodyText   *string           `json:"body_text,omitempty"`
	BodyBase64 []byte            `json:"body_base64,omitempty"`
}

// HostOf is the host a fake file answers for: its file name without .yml,
// when that is a lower-case DNS name.
func HostOf(file string) (string, error) {
	base := path.Base(file)
	if !strings.HasSuffix(base, fakeSuffix) {
		return "", fmt.Errorf("%s: a fake file's name is <host>.yml", file)
	}
	host := strings.TrimSuffix(base, fakeSuffix)
	if !hostPattern.MatchString(host) {
		return "", fmt.Errorf("%s: %q is not a lower-case host name", file, host)
	}
	return host, nil
}

// ParseFakeFile reads one fake file: YAML, checked against
// schemas/fake-file.schema.json. file is its path in the repository, which
// names the host and every error.
func ParseFakeFile(file string, raw []byte, v *contract.Validator) (FakeFile, error) {
	host, err := HostOf(file)
	if err != nil {
		return FakeFile{}, err
	}
	var doc any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return FakeFile{}, fmt.Errorf("%s: %w", file, err)
	}
	j, err := json.Marshal(doc)
	if err != nil {
		return FakeFile{}, fmt.Errorf("%s: %w", file, err)
	}
	if err := v.Validate(contract.KindFakeFile, j); err != nil {
		return FakeFile{}, fmt.Errorf("%s: %w", file, err)
	}
	f := FakeFile{Host: host, Path: file}
	if err := json.Unmarshal(j, &f.Pairs); err != nil {
		return FakeFile{}, fmt.Errorf("%s: %w", file, err)
	}
	return f, nil
}

// Nameable reports a host that is a lower-case DNS name or an IP address,
// so text such as a warning can name it without carrying the app's
// markup.
func Nameable(host string) bool {
	return hostPattern.MatchString(host) || net.ParseIP(host) != nil
}
