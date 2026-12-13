// Package docker is a minimal Docker Engine API client: just the calls the
// judge needs to run one sandbox container (create, attach, start, kill,
// inspect, remove), over the daemon's Unix socket or plain TCP.
//
// A dependency-free client keeps the judge small and makes every option sent
// to the daemon visible in one place (see sandbox.containerConfig).
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const apiVersion = "v1.47"

// Client talks to one Docker daemon.
type Client struct {
	network, addr string
	http          *http.Client
}

// New parses a DOCKER_HOST-style address: unix:///var/run/docker.sock
// (default when empty) or tcp://host:port.
func New(host string) (*Client, error) {
	if host == "" {
		host = "unix:///var/run/docker.sock"
	}
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("docker host %q: %w", host, err)
	}
	c := &Client{}
	switch u.Scheme {
	case "unix":
		c.network, c.addr = "unix", u.Path
	case "tcp":
		c.network, c.addr = "tcp", u.Host
	default:
		return nil, fmt.Errorf("docker host %q: unsupported scheme", host)
	}
	c.http = &http.Client{Transport: &http.Transport{
		DialContext:         c.dial,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
	}}
	return c, nil
}

func (c *Client) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, c.network, c.addr)
}

// Error is a non-2xx answer from the daemon.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("docker: %d %s", e.Status, e.Message) }

// IsNotFound reports whether err is a 404 from the daemon.
func IsNotFound(err error) bool {
	var de *Error
	return errors.As(err, &de) && de.Status == http.StatusNotFound
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	u := "http://docker/" + apiVersion + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var m struct{ Message string }
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if json.Unmarshal(b, &m) != nil || m.Message == "" {
			m.Message = strings.TrimSpace(string(b))
		}
		return &Error{Status: resp.StatusCode, Message: m.Message}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// Ping checks the daemon answers.
func (c *Client) Ping(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/_ping", nil, nil, nil)
}

// ImageExists reports whether the image is present locally.
func (c *Client) ImageExists(ctx context.Context, image string) (bool, error) {
	err := c.do(ctx, http.MethodGet, "/images/"+url.PathEscape(image)+"/json", nil, nil, nil)
	if IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// Create creates a container from a raw Engine API config and returns its ID.
func (c *Client) Create(ctx context.Context, name string, config any) (string, error) {
	q := url.Values{}
	if name != "" {
		q.Set("name", name)
	}
	var out struct{ Id string }
	if err := c.do(ctx, http.MethodPost, "/containers/create", q, config, &out); err != nil {
		return "", err
	}
	return out.Id, nil
}

// Start starts a created container.
func (c *Client) Start(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil, nil)
}

// Kill sends SIGKILL. A container that already stopped is not an error.
func (c *Client) Kill(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodPost, "/containers/"+id+"/kill", nil, nil, nil)
	var de *Error
	if errors.As(err, &de) && (de.Status == http.StatusConflict || de.Status == http.StatusNotFound) {
		return nil
	}
	return err
}

// Remove force-removes a container and its anonymous volumes.
func (c *Client) Remove(ctx context.Context, id string) error {
	q := url.Values{"force": {"1"}, "v": {"1"}}
	err := c.do(ctx, http.MethodDelete, "/containers/"+id, q, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// State is the part of container inspection the judge uses.
type State struct {
	Running   bool
	OOMKilled bool
	ExitCode  int
	Error     string
}

// Inspect returns the container's state.
func (c *Client) Inspect(ctx context.Context, id string) (State, error) {
	var out struct{ State State }
	err := c.do(ctx, http.MethodGet, "/containers/"+id+"/json", nil, nil, &out)
	return out.State, err
}

// ListByLabel returns IDs of all containers (running or not) with the label.
func (c *Client) ListByLabel(ctx context.Context, label string) ([]string, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {label}})
	q := url.Values{"all": {"1"}, "filters": {string(filters)}}
	var out []struct{ Id string }
	if err := c.do(ctx, http.MethodGet, "/containers/json", q, nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, len(out))
	for i, x := range out {
		ids[i] = x.Id
	}
	return ids, nil
}

// Stream is an attached container's stdio: write to stdin, read the
// demultiplexed stdout and stderr.
type Stream struct {
	conn net.Conn
	br   *bufio.Reader
}

// Attach hijacks the connection for the container's stdin/stdout/stderr.
// Call it before Start so no output is missed.
func (c *Client) Attach(ctx context.Context, id string) (*Stream, error) {
	conn, err := c.dial(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	req, _ := http.NewRequest(http.MethodPost,
		"http://docker/"+apiVersion+"/containers/"+id+"/attach?stream=1&stdin=1&stdout=1&stderr=1", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "tcp")
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		conn.Close()
		return nil, &Error{Status: resp.StatusCode, Message: strings.TrimSpace(string(b))}
	}
	return &Stream{conn: conn, br: br}, nil
}

// Write sends bytes to the container's stdin.
func (s *Stream) Write(p []byte) (int, error) { return s.conn.Write(p) }

// CloseWrite closes stdin (the container sees EOF) and keeps reading open.
func (s *Stream) CloseWrite() error {
	if cw, ok := s.conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.New("connection cannot half-close")
}

// Close closes the connection.
func (s *Stream) Close() error { return s.conn.Close() }

// Demux copies the multiplexed output to stdout and stderr until EOF.
// Frame: [stream(1) 0 0 0 size(4, big endian)] payload.
func (s *Stream) Demux(stdout, stderr io.Writer) error {
	var hdr [8]byte
	for {
		if _, err := io.ReadFull(s.br, hdr[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		n := int64(binary.BigEndian.Uint32(hdr[4:]))
		dst := io.Discard
		switch hdr[0] {
		case 1:
			dst = stdout
		case 2:
			dst = stderr
		}
		if _, err := io.CopyN(dst, s.br, n); err != nil {
			return err
		}
	}
}
