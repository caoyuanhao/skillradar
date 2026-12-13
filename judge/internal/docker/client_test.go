package docker

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"testing"
)

func frame(stream byte, payload string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(payload)))
	return append(h, payload...)
}

func TestDemux(t *testing.T) {
	var raw []byte
	raw = append(raw, frame(1, "hello ")...)
	raw = append(raw, frame(2, "warn")...)
	raw = append(raw, frame(1, "world")...)
	raw = append(raw, frame(0, "stdin echo ignored")...)
	s := &Stream{br: bufio.NewReader(bytes.NewReader(raw))}
	var out, errOut bytes.Buffer
	if err := s.Demux(&out, &errOut); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hello world" || errOut.String() != "warn" {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

func TestDemuxTruncatedFrame(t *testing.T) {
	raw := frame(1, "hello")
	s := &Stream{br: bufio.NewReader(bytes.NewReader(raw[:len(raw)-2]))}
	var out bytes.Buffer
	if err := s.Demux(&out, &out); err == nil {
		t.Fatal("truncated frame not reported")
	}
}

func TestNewHost(t *testing.T) {
	for _, h := range []string{"", "unix:///var/run/docker.sock", "tcp://127.0.0.1:2375"} {
		if _, err := New(h); err != nil {
			t.Errorf("%q: %v", h, err)
		}
	}
	if _, err := New("npipe:////./pipe/docker_engine"); err == nil {
		t.Error("npipe accepted")
	}
}
