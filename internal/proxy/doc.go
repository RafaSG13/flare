// Package proxy is a reverse HTTP proxy that records the model API traffic of
// a harness run: raw request and response bodies, status, sizes and latencies.
// The harness is pointed at the proxy's local address instead of the API.
//
// Credentials are forwarded to the upstream untouched but are redacted from
// every record.
//
// Dependencies: trace only (for the request summary). The package opens a
// local listener and dials the upstream; it touches no files.
package proxy
