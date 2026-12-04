package diagnostics

import (
	"context"
	"strings"
	"testing"
)

func fake(out string, code int) (*Client, *[][]string) {
	var calls [][]string
	c := &Client{run: func(_ context.Context, name string, args ...string) ([]byte, int, error) {
		calls = append(calls, append([]string{name}, args...))
		return []byte(out), code, nil
	}}
	return c, &calls
}

func TestPingArgs(t *testing.T) {
	c, calls := fake("PING 1.1.1.1", 0)
	r, err := c.Ping(context.Background(), "1.1.1.1", 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if r.Output != "PING 1.1.1.1" || r.ExitCode != 0 {
		t.Fatalf("result = %+v", r)
	}
	got := strings.Join((*calls)[0], " ")
	if got != "ping -c 4 -W 2 1.1.1.1" {
		t.Fatalf("args = %s", got)
	}
}

func TestRejectsInjection(t *testing.T) {
	c, calls := fake("", 0)
	for _, h := range []string{"1.1.1.1;reboot", "a|b", "$(id)", "-c 9", "a b"} {
		if _, err := c.Ping(context.Background(), h, 1, 1); err == nil {
			t.Fatalf("host %q should be rejected", h)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("no command should run: %v", *calls)
	}
	if _, err := c.Ping(context.Background(), "example.com", 0, 1); err == nil {
		t.Fatal("count 0 should fail")
	}
	if _, err := c.Traceroute(context.Background(), "example.com", 99); err == nil {
		t.Fatal("hops 99 should fail")
	}
	if _, err := c.Nslookup(context.Background(), "example.com", "1.1.1.1;reboot"); err == nil {
		t.Fatal("bad server should fail")
	}
}

func TestTracerouteNslookup(t *testing.T) {
	c, calls := fake("out", 1)
	if _, err := c.Traceroute(context.Background(), "example.com", 12); err != nil {
		t.Fatal(err)
	}
	if strings.Join((*calls)[0], " ") != "traceroute -m 12 -w 2 -n example.com" {
		t.Fatalf("traceroute args = %v", (*calls)[0])
	}
	if _, err := c.Nslookup(context.Background(), "example.com", "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	if strings.Join((*calls)[1], " ") != "nslookup example.com 1.1.1.1" {
		t.Fatalf("nslookup args = %v", (*calls)[1])
	}
}

func TestTruncate(t *testing.T) {
	c, _ := fake(strings.Repeat("x", maxOutput+100), 0)
	r, err := c.Ping(context.Background(), "1.1.1.1", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || len(r.Output) > maxOutput+8 {
		t.Fatalf("truncated=%v len=%d", r.Truncated, len(r.Output))
	}
}
