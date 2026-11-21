package store

import (
	"regexp"
	"testing"
	"time"
)

func TestNewID(t *testing.T) {
	t0 := time.Date(2026, 1, 21, 9, 30, 15, 0, time.UTC)
	later := t0.Add(2 * time.Second)

	tests := []struct {
		name string
		a, b func() string
		want func(a, b string) bool
		desc string
	}{
		{
			name: "same time and content give the same ID",
			a:    func() string { return newID(t0, []byte("x")) },
			b:    func() string { return newID(t0, []byte("x")) },
			want: func(a, b string) bool { return a == b },
			desc: "equal",
		},
		{
			name: "different content gives a different ID",
			a:    func() string { return newID(t0, []byte("x")) },
			b:    func() string { return newID(t0, []byte("y")) },
			want: func(a, b string) bool { return a != b },
			desc: "different",
		},
		{
			name: "later time sorts after as a string",
			a:    func() string { return newID(t0, []byte("x")) },
			b:    func() string { return newID(later, []byte("x")) },
			want: func(a, b string) bool { return b > a },
			desc: "b > a",
		},
		{
			name: "later time sorts after whatever the hashes are",
			a:    func() string { return newID(t0, []byte("zzz")) },
			b:    func() string { return newID(later, []byte("aaa")) },
			want: func(a, b string) bool { return b > a },
			desc: "b > a",
		},
		{
			name: "time zone does not change the ID",
			a:    func() string { return newID(t0, []byte("x")) },
			b: func() string {
				return newID(t0.In(time.FixedZone("UTC+5", 5*3600)), []byte("x"))
			},
			want: func(a, b string) bool { return a == b },
			desc: "equal",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a, b := tc.a(), tc.b()
			if !tc.want(a, b) {
				t.Errorf("a=%q b=%q, want %s", a, b, tc.desc)
			}
		})
	}
}

func TestNewIDFormat(t *testing.T) {
	got := newID(time.Date(2026, 1, 21, 9, 30, 15, 0, time.UTC), []byte("x"))
	if !regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-f]{8}$`).MatchString(got) {
		t.Errorf("newID = %q, does not match YYYYMMDDTHHMMSSZ-<8 hex>", got)
	}
}
