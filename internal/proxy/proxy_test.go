package proxy_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/proxy"
	"github.com/RafaSG13/flare/internal/trace"
)

func start(t *testing.T, upstream string) *proxy.Proxy {
	t.Helper()
	p, err := proxy.Start(upstream)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func TestForwardsAndRecords(t *testing.T) {
	var gotPath, gotAuth, gotBody, gotEncoding string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotBody, gotEncoding = r.URL.RequestURI(), r.Header.Get("Authorization"), string(b), r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusCreated)
		fl := w.(http.Flusher)
		io.WriteString(w, "data: one\n\n")
		fl.Flush()
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, "data: two\n\n")
	}))
	defer up.Close()
	p := start(t, up.URL+"/prefix")

	req, _ := http.NewRequest("POST", p.URL()+"/v1/messages?beta=true", strings.NewReader(`{"model":"m"}`))
	req.Header.Set("Authorization", "Bearer sk-secret")
	req.Header.Set("X-Api-Key", "sk-secret")
	req.Header.Set("Accept-Encoding", "br")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != 201 || resp.Header.Get("X-Upstream") != "yes" || string(body) != "data: one\n\ndata: two\n\n" {
		t.Errorf("got %d %q header %q, want 201 with the upstream stream", resp.StatusCode, body, resp.Header.Get("X-Upstream"))
	}
	if gotPath != "/prefix/v1/messages?beta=true" || gotBody != `{"model":"m"}` || gotAuth != "Bearer sk-secret" {
		t.Errorf("upstream saw path %q body %q auth %q", gotPath, gotBody, gotAuth)
	}
	if gotEncoding == "br" {
		t.Errorf("client Accept-Encoding forwarded; the proxy must negotiate encoding itself")
	}

	recs := p.Records()
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	r := recs[0]
	if r.Seq != 1 || r.Method != "POST" || r.Path != "/v1/messages?beta=true" || r.Status != 201 {
		t.Errorf("record %+v", r)
	}
	if r.RequestBody != `{"model":"m"}` || r.ResponseBody != "data: one\n\ndata: two\n\n" || r.RequestBytes != 13 || r.ResponseBytes != 22 {
		t.Errorf("bodies/bytes: %q %q %d %d", r.RequestBody, r.ResponseBody, r.RequestBytes, r.ResponseBytes)
	}
	if r.TTFBMs >= 100 || r.DurationMs < 140 {
		t.Errorf("ttfb %.1fms duration %.1fms, want ttfb well below the 150ms gap and duration above it", r.TTFBMs, r.DurationMs)
	}
	for _, h := range []string{"Authorization", "X-Api-Key"} {
		if v := r.RequestHeader.Get(h); v != "[redacted]" {
			t.Errorf("header %s = %q in record, want redacted", h, v)
		}
	}
	if s := r.Summary(); s.Status != 201 || s.DurationMs != r.DurationMs || s.RequestBytes != 13 {
		t.Errorf("Summary() = %+v", s)
	}
}

func TestDecodesGzipUpstream(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Errorf("upstream Accept-Encoding %q, want gzip negotiated by the proxy", r.Header.Get("Accept-Encoding"))
		}
		w.Header().Set("Content-Encoding", "gzip")
		zw := gzip.NewWriter(w)
		zw.Write([]byte(`{"ok":true}`))
		zw.Close()
	}))
	defer up.Close()
	p := start(t, up.URL)

	resp, err := http.Get(p.URL() + "/x")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != `{"ok":true}` || resp.Header.Get("Content-Encoding") != "" {
		t.Errorf("client got %q with encoding %q, want plain JSON", body, resp.Header.Get("Content-Encoding"))
	}
	if r := p.Records()[0]; r.ResponseBody != `{"ok":true}` {
		t.Errorf("recorded %q, want decoded body", r.ResponseBody)
	}
}

func TestUpstreamDown(t *testing.T) {
	up := httptest.NewServer(http.NotFoundHandler())
	url := up.URL
	up.Close()
	p := start(t, url)

	resp, err := http.Get(p.URL() + "/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status %d, want 502", resp.StatusCode)
	}
	if r := p.Records()[0]; r.Error == "" || r.Status != 0 {
		t.Errorf("record %+v, want a transport error and no status", r)
	}
}

func TestRecordsInStartOrderAndRedirectsPassThrough(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(100 * time.Millisecond)
		}
		if r.URL.Path == "/redir" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		}
	}))
	defer up.Close()
	p := start(t, up.URL)

	done := make(chan struct{})
	go func() {
		http.Get(p.URL() + "/slow")
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(p.URL() + "/redir")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	<-done

	if resp.StatusCode != 302 || resp.Header.Get("Location") != "/elsewhere" {
		t.Errorf("got %d Location %q, want the redirect passed to the client", resp.StatusCode, resp.Header.Get("Location"))
	}
	recs := p.Records()
	if len(recs) != 2 || recs[0].Path != "/slow" || recs[1].Path != "/redir" || recs[0].Seq != 1 || recs[1].Seq != 2 {
		t.Errorf("records %+v, want /slow then /redir numbered by start", recs)
	}
}

func TestStartRejectsBadUpstream(t *testing.T) {
	for _, u := range []string{"", "api.anthropic.com", "ftp://x", "http://"} {
		if _, err := proxy.Start(u); err == nil || !strings.Contains(err.Error(), "invalid upstream") {
			t.Errorf("Start(%q) error = %v, want invalid upstream", u, err)
		}
	}
}

func TestLargeBodyIsCountedAndCapped(t *testing.T) {
	big := bytes.Repeat([]byte("a"), proxy.MaxBody+1000)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(big) }))
	defer up.Close()
	p := start(t, up.URL)
	resp, err := http.Get(p.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	r := p.Records()[0]
	if n != int64(len(big)) || r.ResponseBytes != int64(len(big)) || len(r.ResponseBody) != proxy.MaxBody || !r.Truncated {
		t.Errorf("client %d bytes, recorded %d bytes/%d kept, truncated=%v", n, r.ResponseBytes, len(r.ResponseBody), r.Truncated)
	}
}

func TestUsageFromAnthropicResponses(t *testing.T) {
	sse := `event: message_start
data: {"type":"message_start","message":{"model":"claude-x","usage":{"input_tokens":2,"cache_creation_input_tokens":100,"cache_read_input_tokens":50,"output_tokens":20}}}

event: content_block_delta
data: {"type":"content_block_delta","delta":{"text":"hi"}}

event: message_delta
data: {"type":"message_delta","usage":{"input_tokens":2,"cache_creation_input_tokens":100,"cache_read_input_tokens":50,"output_tokens":99}}

event: message_stop
data: {"type":"message_stop"}

`
	tests := []struct {
		name      string
		body      string
		status    int
		wantModel string
		want      *trace.Usage
	}{
		{"stream uses the final delta", sse, 200, "claude-x", &trace.Usage{InputTokens: 2, OutputTokens: 99, CacheReadTokens: 50, CacheWriteTokens: 100}},
		{"stream cut before the delta falls back to message_start", strings.SplitN(sse, "event: message_delta", 2)[0], 200, "claude-x", &trace.Usage{InputTokens: 2, OutputTokens: 20, CacheReadTokens: 50, CacheWriteTokens: 100}},
		{"delta with output only keeps message_start input", strings.Replace(sse, `"usage":{"input_tokens":2,"cache_creation_input_tokens":100,"cache_read_input_tokens":50,"output_tokens":99}}`, `"usage":{"output_tokens":99}}`, 1), 200, "claude-x", &trace.Usage{InputTokens: 2, OutputTokens: 99, CacheReadTokens: 50, CacheWriteTokens: 100}},
		{"plain JSON message", `{"model":"claude-y","usage":{"input_tokens":7,"output_tokens":3}}`, 200, "claude-y", &trace.Usage{InputTokens: 7, OutputTokens: 3}},
		{"error body has no usage", `{"type":"error","error":{"message":"x"}}`, 200, "req-model", nil},
		{"non-200 is not parsed", sse, 429, "req-model", nil},
		{"other provider", `{"id":"x","choices":[]}`, 200, "req-model", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer up.Close()
			p := start(t, up.URL)
			resp, err := http.Post(p.URL()+"/v1/messages", "application/json", strings.NewReader(`{"model":"req-model"}`))
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			r := p.Records()[0]
			if !reflect.DeepEqual(r.Usage, tt.want) || r.Model != tt.wantModel {
				t.Errorf("model %q usage %+v, want %q %+v", r.Model, r.Usage, tt.wantModel, tt.want)
			}
			if s := r.Summary(); !reflect.DeepEqual(s.Usage, tt.want) || s.Model != tt.wantModel {
				t.Errorf("Summary model %q usage %+v", s.Model, s.Usage)
			}
		})
	}
}
