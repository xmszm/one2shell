package main

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const updateMirror = "https://gh-proxy.com/"

// updateArchiveURL reports whether the request targets a one2shell release
// update archive or delta. Manifests and every other URL never use the mirror.
func updateArchiveURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "github.com") {
		return false
	}
	if !strings.HasPrefix(u.Path, "/xmszm/one2shell/releases/download/") {
		return false
	}
	return strings.HasSuffix(u.Path, ".tar.gz") || strings.HasSuffix(u.Path, ".delta")
}

func setupUpdateAcceleration() {
	base := netproxy.Transport().Clone()
	mygo.Updater.SetHTTPClient(&http.Client{Transport: &mirrorTransport{
		base: base,
		enabled: func() bool {
			return cfg != nil && cfg.Peek().Accelerate
		},
	}})
}

type mirrorTransport struct {
	base    http.RoundTripper
	enabled func() bool
}

func httpsRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" {
		return errors.New("updates need HTTPS")
	}
	return nil
}

func (t *mirrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.enabled == nil || !t.enabled() || !updateArchiveURL(req.URL) {
		return t.base.RoundTrip(req)
	}
	original := req.URL.String()
	client := &http.Client{Transport: t.base, CheckRedirect: httpsRedirectPolicy}
	resp, err := client.Do(req.Clone(req.Context()))
	if err == nil && resp.StatusCode >= 200 && resp.StatusCode < 400 {
		if resp.StatusCode == http.StatusOK {
			resp.Body = &mirrorBody{body: resp.Body, req: req, original: original, transport: t}
		}
		return resp, nil
	}
	if resp != nil {
		resp.Body.Close()
	}
	return t.mirror(req, original, 0)
}

func (t *mirrorTransport) mirror(req *http.Request, original string, skip int64) (*http.Response, error) {
	target, err := url.Parse(updateMirror + original)
	if err != nil {
		return nil, err
	}
	clone := req.Clone(req.Context())
	clone.URL = target
	clone.Host = target.Host
	clone.RequestURI = ""
	clone.Header.Del("Range")
	client := &http.Client{Transport: t.base, CheckRedirect: httpsRedirectPolicy}
	resp, err := client.Do(clone)
	if err != nil {
		return nil, err
	}
	if skip > 0 {
		if _, err := io.CopyN(io.Discard, resp.Body, skip); err != nil {
			resp.Body.Close()
			return nil, err
		}
	}
	return resp, nil
}

// mirrorBody retries an interrupted archive download from the mirror,
// skipping the bytes already delivered to the updater.
type mirrorBody struct {
	body      io.ReadCloser
	req       *http.Request
	original  string
	transport *mirrorTransport
	read      int64
	mirrored  bool
}

func (b *mirrorBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	b.read += int64(n)
	if err == nil || err == io.EOF || b.mirrored {
		return n, err
	}
	b.body.Close()
	resp, retryErr := b.transport.mirror(b.req, b.original, b.read)
	if retryErr != nil {
		return n, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return n, err
	}
	b.body = resp.Body
	b.mirrored = true
	if n == len(p) {
		return n, nil
	}
	m, mErr := b.body.Read(p[n:])
	if mErr == io.EOF && m == 0 {
		return n, nil
	}
	return n + m, mErr
}

func (b *mirrorBody) Close() error {
	return b.body.Close()
}
