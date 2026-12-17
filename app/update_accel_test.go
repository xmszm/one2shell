package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type funcTransport func(*http.Request) (*http.Response, error)

func (f funcTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const archiveURL = "https://github.com/xmszm/one2shell/releases/download/v1.2.3/one2shell-1.2.3-windows-amd64.tar.gz"
const manifestURL = "https://github.com/xmszm/one2shell/releases/latest/download/update-windows-amd64.json"

func requestFor(t *testing.T, raw string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestMirrorOnlyFallbackForArchive(t *testing.T) {
	var seen []string
	base := funcTransport(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.String())
		if strings.HasPrefix(r.URL.String(), updateMirror) {
			return response(http.StatusOK, "archive-from-mirror"), nil
		}
		return nil, errors.New("github blocked")
	})
	enabled := true
	tr := &mirrorTransport{base: base, enabled: func() bool { return enabled }}

	resp, err := tr.RoundTrip(requestFor(t, archiveURL))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "archive-from-mirror" || len(seen) != 2 || seen[1] != updateMirror+archiveURL {
		t.Fatalf("body=%q seen=%v", body, seen)
	}

	seen = nil
	enabled = false
	if _, err := tr.RoundTrip(requestFor(t, archiveURL)); err == nil || len(seen) != 1 {
		t.Fatalf("disabled transport used mirror: %v", seen)
	}

	seen = nil
	enabled = true
	if _, err := tr.RoundTrip(requestFor(t, manifestURL)); err == nil || len(seen) != 1 || strings.HasPrefix(seen[0], updateMirror) {
		t.Fatalf("manifest was mirrored: %v", seen)
	}
}

func TestMirrorFallbackFollowsDirectRedirectFailure(t *testing.T) {
	var seen []string
	base := funcTransport(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.String())
		switch {
		case strings.HasPrefix(r.URL.String(), updateMirror):
			return response(http.StatusOK, "mirror-content"), nil
		case r.URL.Host == "github.com":
			h := make(http.Header)
			h.Set("Location", "https://release-assets.githubusercontent.com/file")
			return &http.Response{StatusCode: http.StatusFound, Header: h, Body: http.NoBody}, nil
		default:
			return nil, errors.New("cdn blocked")
		}
	})
	tr := &mirrorTransport{base: base, enabled: func() bool { return true }}
	resp, err := tr.RoundTrip(requestFor(t, archiveURL))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "mirror-content" || len(seen) != 3 {
		t.Fatalf("body=%q seen=%v", body, seen)
	}
}

type brokenBody struct {
	first []byte
	read  bool
}

func (b *brokenBody) Read(p []byte) (int, error) {
	if !b.read {
		b.read = true
		n := copy(p, b.first)
		return n, nil
	}
	return 0, errors.New("connection reset")
}
func (b *brokenBody) Close() error { return nil }

func TestMirrorResumesPartialBody(t *testing.T) {
	base := funcTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.String(), updateMirror) {
			return response(http.StatusOK, "hello world"), nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: &brokenBody{first: []byte("hello ")}}, nil
	})
	tr := &mirrorTransport{base: base, enabled: func() bool { return true }}
	resp, err := tr.RoundTrip(requestFor(t, archiveURL))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || !bytes.Equal(body, []byte("hello world")) {
		t.Fatalf("body=%q err=%v", body, err)
	}
}
