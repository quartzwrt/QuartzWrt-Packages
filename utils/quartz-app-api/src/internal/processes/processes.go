// Package processes 提供只读进程表（BusyBox ps w）。
//
// 只读：不提供 kill/signal；输出最多 500 行。
package processes

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Process struct {
	PID     int    `json:"pid"`
	User    string `json:"user"`
	VszKB   int    `json:"vsz_kb"`
	State   string `json:"state"`
	Command string `json:"command"`
}

type Result struct {
	Count     int       `json:"count"`
	Processes []Process `json:"processes"`
}

func List(ctx context.Context) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	path, err := exec.LookPath("ps")
	if err != nil {
		for _, p := range []string{"/bin/ps", "/usr/bin/ps"} {
			if st, e := os.Stat(p); e == nil && !st.IsDir() {
				path, err = p, nil
				break
			}
		}
	}
	if err != nil {
		return Result{}, fmt.Errorf("ps not found")
	}
	out, err := exec.CommandContext(ctx, path, "w").CombinedOutput()
	if err != nil {
		return Result{}, fmt.Errorf("ps failed: %w", err)
	}
	procs := parsePS(string(out))
	return Result{Count: len(procs), Processes: procs}, nil
}

func parsePS(out string) []Process {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	procs := make([]Process, 0, len(lines))
	for i, line := range lines {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		procs = append(procs, Process{
			PID:     pid,
			User:    fields[1],
			VszKB:   parseVSZ(fields[2]),
			State:   fields[3],
			Command: strings.Join(fields[4:], " "),
		})
		if len(procs) >= 500 {
			break
		}
	}
	return procs
}

// parseVSZ：BusyBox ps 的 VSZ 可能是 "1772"（KiB）或 "1239m"（MiB）。
func parseVSZ(s string) int {
	mult := 1
	if strings.HasSuffix(s, "m") {
		mult = 1024
		s = strings.TrimSuffix(s, "m")
	} else if strings.HasSuffix(s, "g") {
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "g")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int(f * float64(mult))
}
