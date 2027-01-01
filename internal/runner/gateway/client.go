package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/MattJColes/feature-complete/internal/core/deps"
)

// clientTimeout bounds one control call. A default to tune.
const clientTimeout = 30 * time.Second

// Client is the runner's side of the control path.
type Client struct {
	// Base is the gateway's address, such as http://172.18.0.5:3128.
	Base  string
	Token string
	// HTTP sends the calls. Nil means one default client with no proxy,
	// built on first use and reused, so polling does not leak transports.
	HTTP  *http.Client
	once  sync.Once
	dflt  *http.Client
	fakes map[string]bool
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	c.once.Do(func() {
		c.dflt = &http.Client{Timeout: clientTimeout, Transport: &http.Transport{Proxy: nil}}
	})
	return c.dflt
}

func (c *Client) do(ctx context.Context, method, action string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.Base+controlPrefix+c.Token+"/"+action, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("gateway %s: %w", action, err)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		// The URL holds the token; the error must not.
		return fmt.Errorf("gateway %s: %w", action, scrub(err, c.Token))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return fmt.Errorf("gateway %s: %w", action, err)
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("gateway %s: %s: %s", action, resp.Status, bytes.TrimSpace(raw))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("gateway %s: %w", action, err)
	}
	return nil
}

// LoadFakes hands the gateway the fake files it answers from.
func (c *Client) LoadFakes(ctx context.Context, files []deps.FakeFile) error {
	if files == nil {
		files = []deps.FakeFile{}
	}
	body, err := json.Marshal(files)
	if err != nil {
		return fmt.Errorf("gateway fakes: %w", err)
	}
	if err := c.do(ctx, http.MethodPut, "fakes", body, nil); err != nil {
		return err
	}
	c.fakes = make(map[string]bool, len(files))
	for _, file := range files {
		c.fakes[file.Host] = true
	}
	return nil
}

// Scope marks the start of a stretch of the run, such as a criterion
// attempt (ac-1/a1): the pairs' order starts again and the calls after it
// carry the scope. It returns the index of the next call.
func (c *Client) Scope(ctx context.Context, scope string) (int, error) {
	body, err := json.Marshal(map[string]string{"scope": scope})
	if err != nil {
		return 0, fmt.Errorf("gateway scope: %w", err)
	}
	var out struct {
		Next int `json:"next"`
	}
	if err := c.do(ctx, http.MethodPost, "scope", body, &out); err != nil {
		return 0, err
	}
	return out.Next, nil
}

// Calls reads the calls from index since on, and the index to read from
// next. Reading changes nothing, so it is safe to repeat.
func (c *Client) Calls(ctx context.Context, since int) ([]deps.Call, int, error) {
	var page callsPage
	if err := c.do(ctx, http.MethodGet, "calls?since="+strconv.Itoa(since), nil, &page); err != nil {
		return nil, 0, err
	}
	return page.Calls, page.Next, nil
}

// scrub replaces the token in an error's text.
func scrub(err error, token string) error {
	if token == "" {
		return err
	}
	return &scrubbed{msg: string(bytes.ReplaceAll([]byte(err.Error()), []byte(token), []byte("<token>")))}
}

type scrubbed struct{ msg string }

func (e *scrubbed) Error() string { return e.msg }
