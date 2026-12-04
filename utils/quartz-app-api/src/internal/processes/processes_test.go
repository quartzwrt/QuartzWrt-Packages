package processes

import "testing"

func TestParsePS(t *testing.T) {
	const out = `  PID USER       VSZ STAT COMMAND
    1 root      1772 S    /sbin/procd
 4417 root      1239m S    /usr/sbin/quartz-daemon
    2 root         0 SW   [kthreadd]
bad line`
	p := parsePS(out)
	if len(p) != 3 {
		t.Fatalf("len = %d", len(p))
	}
	if p[0].PID != 1 || p[0].Command != "/sbin/procd" {
		t.Fatalf("p0 = %+v", p[0])
	}
	if p[1].VszKB != 1239*1024 {
		t.Fatalf("vsz = %d", p[1].VszKB)
	}
	if p[2].Command != "[kthreadd]" || p[2].VszKB != 0 {
		t.Fatalf("p2 = %+v", p[2])
	}
}
