package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/RafaSG13/flare/internal/trace"
)

// MaxBody caps how much of each request or response body a Record keeps. The
// byte counts always reflect the full body.
const MaxBody = 16 << 20

// Record is one proxied request. It marshals to one line of the capture file.
type Record struct {
	Seq            int          `json:"seq"`
	Method         string       `json:"method"`
	Path           string       `json:"path"`
	Status         int          `json:"status"`
	Start          time.Time    `json:"start"`
	TTFBMs         float64      `json:"ttfb_ms"`
	DurationMs     float64      `json:"duration_ms"`
	RequestBytes   int64        `json:"request_bytes"`
	ResponseBytes  int64        `json:"response_bytes"`
	Error          string       `json:"error,omitempty"`
	RequestHeader  http.Header  `json:"request_headers"`
	ResponseHeader http.Header  `json:"response_headers,omitempty"`
	RequestBody    string       `json:"request_body"`
	ResponseBody   string       `json:"response_body,omitempty"`
	Truncated      bool         `json:"truncated,omitempty"` // a body exceeded MaxBody
	Model          string       `json:"model,omitempty"`     // from the response, else the request
	Usage          *trace.Usage `json:"usage,omitempty"`     // Anthropic Messages responses only
}

// Summary returns the record without headers and bodies, as stored in a trace.
func (r Record) Summary() trace.Request {
	return trace.Request{
		Method: r.Method, Path: r.Path, Status: r.Status, Start: r.Start,
		TTFBMs: r.TTFBMs, DurationMs: r.DurationMs,
		RequestBytes: r.RequestBytes, ResponseBytes: r.ResponseBytes, Error: r.Error,
		Model: r.Model, Usage: r.Usage,
	}
}

// Proxy forwards requests to one upstream and records them.
type Proxy struct {
	upstream *url.URL
	client   *http.Client
	srv      *http.Server
	ln       net.Listener

	inflight sync.WaitGroup // handlers still running; a record is added when its handler ends
	mu       sync.Mutex
	records  []Record
}

// Start listens on a free local port and proxies to upstream, a http(s) URL
// whose path, if any, is prefixed to every request path.
func Start(upstream string) (*Proxy, error) {
	u, err := url.Parse(upstream)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("proxy: invalid upstream %q: want an http(s) URL", upstream)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	p := &Proxy{upstream: u, ln: ln, client: &http.Client{
		Transport: http.DefaultTransport,
		// Redirects belong to the client, not to the proxy.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	p.srv = &http.Server{Handler: http.HandlerFunc(p.handle), ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = p.srv.Serve(ln) }()
	return p, nil
}

// URL is the address to give the harness as its API base URL.
func (p *Proxy) URL() string { return "http://" + p.ln.Addr().String() }

// Close stops the listener and drops open connections.
func (p *Proxy) Close() error { return p.srv.Close() }

// Records returns the requests seen so far in start order. It first waits
// briefly for handlers still finishing, since a client can see the last byte
// of a response before the proxy has stored its record.
func (p *Proxy) Records() []Record {
	idle := make(chan struct{})
	go func() { p.inflight.Wait(); close(idle) }()
	select {
	case <-idle:
	case <-time.After(5 * time.Second):
	}
	p.mu.Lock()
	out := append([]Record(nil), p.records...)
	p.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	for i := range out {
		out[i].Seq = i + 1
	}
	return out
}

var hopHeaders = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"}

var secretHeaders = map[string]bool{"Authorization": true, "X-Api-Key": true, "Proxy-Authorization": true, "Cookie": true, "Set-Cookie": true}

func (p *Proxy) handle(w http.ResponseWriter, r *http.Request) {
	p.inflight.Add(1)
	defer p.inflight.Done()
	rec := Record{Method: r.Method, Path: r.URL.RequestURI(), RequestHeader: redact(r.Header)}

	reqBody, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "flare proxy: reading request: "+err.Error(), http.StatusBadRequest)
		return
	}
	rec.RequestBytes = int64(len(reqBody))
	rec.RequestBody, rec.Truncated = capString(reqBody, rec.Truncated)

	target := *p.upstream
	target.Path = strings.TrimRight(p.upstream.Path, "/") + r.URL.Path
	target.RawQuery = r.URL.RawQuery
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), bytes.NewReader(reqBody))
	if err != nil {
		http.Error(w, "flare proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	out.Header = r.Header.Clone()
	for _, h := range hopHeaders {
		out.Header.Del(h)
	}
	// Let the transport negotiate gzip itself and hand us decoded bytes.
	out.Header.Del("Accept-Encoding")
	out.ContentLength = int64(len(reqBody))

	rec.Start = time.Now()
	resp, err := p.client.Do(out)
	if err != nil {
		rec.Error = err.Error()
		rec.DurationMs = ms(time.Since(rec.Start))
		p.add(rec)
		http.Error(w, "flare proxy: upstream: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	rec.Status = resp.StatusCode
	rec.ResponseHeader = redact(resp.Header)
	for k, vs := range resp.Header {
		w.Header()[k] = append([]string(nil), vs...)
	}
	for _, h := range hopHeaders {
		w.Header().Del(h)
	}
	w.WriteHeader(resp.StatusCode)

	flusher, _ := w.(http.Flusher)
	var body bytes.Buffer
	gotByte := false
	buf := make([]byte, 32<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if !gotByte {
				gotByte = true
				rec.TTFBMs = ms(time.Since(rec.Start))
			}
			rec.ResponseBytes += int64(n)
			if room := MaxBody - body.Len(); room > 0 {
				body.Write(buf[:min(n, room)])
			}
			if rec.ResponseBytes > MaxBody {
				rec.Truncated = true
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				rec.Error = "client: " + werr.Error()
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) && !errors.Is(rerr, context.Canceled) {
				rec.Error = "upstream body: " + rerr.Error()
			}
			break
		}
	}
	rec.DurationMs = ms(time.Since(rec.Start))
	rec.ResponseBody = body.String()
	if rec.Status == http.StatusOK {
		rec.Model, rec.Usage = parseAnthropic(rec.ResponseBody)
	}
	if rec.Model == "" {
		rec.Model = requestModel(rec.RequestBody)
	}
	p.add(rec)
}

func (p *Proxy) add(r Record) {
	p.mu.Lock()
	p.records = append(p.records, r)
	p.mu.Unlock()
}

func capString(b []byte, truncated bool) (string, bool) {
	if len(b) > MaxBody {
		return string(b[:MaxBody]), true
	}
	return string(b), truncated
}

func redact(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, vs := range h {
		if secretHeaders[http.CanonicalHeaderKey(k)] {
			out[k] = []string{"[redacted]"}
			continue
		}
		out[k] = append([]string(nil), vs...)
	}
	return out
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
