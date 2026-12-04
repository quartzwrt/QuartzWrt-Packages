// Package diagnostics 提供只读网络诊断：ping / traceroute / nslookup。
//
// 安全：host 只允许 IP 或 DNS 名（字母数字 . : _ -），server 只允许 IP；
// 命令用 argv 执行，不拼 shell；输出上限 64 KiB，单次预算 15s。
package diagnostics

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const maxOutput = 64 << 10

type Result struct {
	Output    string `json:"output"`
	ExitCode  int    `json:"exit_code"`
	ElapsedMs int64  `json:"elapsed_ms"`
	Truncated bool   `json:"truncated"`
}

type Client struct {
	run func(ctx context.Context, name string, args ...string) ([]byte, int, error)
}

func New() *Client { return &Client{run: execRun} }

func execRun(ctx context.Context, name string, args ...string) ([]byte, int, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		// rpcd 环境的 PATH 可能不含 /bin；常见工具实际在 /bin 或 /usr/bin。
		for _, dir := range []string{"/bin", "/usr/bin", "/usr/sbin", "/sbin"} {
			candidate := dir + "/" + name
			if st, e := os.Stat(candidate); e == nil && !st.IsDir() {
				p, err = candidate, nil
				break
			}
		}
	}
	if err != nil || p == "" {
		return nil, -1, fmt.Errorf("executable not found: %s", name)
	}
	cmd := exec.CommandContext(ctx, p, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return out, ee.ExitCode(), nil
		}
		return out, -1, err
	}
	return out, 0, nil
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._:-]{0,251}[A-Za-z0-9])?$`)

func validHost(h string) bool {
	h = strings.TrimSpace(h)
	if h == "" || strings.HasPrefix(h, "-") || strings.Contains(h, "..") {
		return false
	}
	if net.ParseIP(h) != nil {
		return true
	}
	return hostRe.MatchString(h)
}

func validServer(s string) bool {
	return s == "" || net.ParseIP(strings.TrimSpace(s)) != nil
}

func (c *Client) Ping(ctx context.Context, host string, count, timeout int) (Result, error) {
	if !validHost(host) {
		return Result{}, fmt.Errorf("invalid host")
	}
	if count < 1 || count > 10 {
		return Result{}, fmt.Errorf("count out of range")
	}
	if timeout < 1 || timeout > 10 {
		return Result{}, fmt.Errorf("timeout out of range")
	}
	return c.exec(ctx, "ping", "-c", fmt.Sprint(count), "-W", fmt.Sprint(timeout), host)
}

func (c *Client) Traceroute(ctx context.Context, host string, maxHops int) (Result, error) {
	if !validHost(host) {
		return Result{}, fmt.Errorf("invalid host")
	}
	if maxHops < 1 || maxHops > 30 {
		return Result{}, fmt.Errorf("max hops out of range")
	}
	return c.exec(ctx, "traceroute", "-m", fmt.Sprint(maxHops), "-w", "2", "-n", host)
}

func (c *Client) Nslookup(ctx context.Context, host, server string) (Result, error) {
	if !validHost(host) {
		return Result{}, fmt.Errorf("invalid host")
	}
	if !validServer(server) {
		return Result{}, fmt.Errorf("invalid server")
	}
	args := []string{host}
	if server != "" {
		args = append(args, server)
	}
	return c.exec(ctx, "nslookup", args...)
}

func (c *Client) exec(ctx context.Context, name string, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()
	out, code, err := c.run(ctx, name, args...)
	if err != nil {
		return Result{}, err
	}
	s := string(out)
	truncated := false
	if len(s) > maxOutput {
		s = s[:maxOutput] + "\n…"
		truncated = true
	}
	return Result{
		Output:    s,
		ExitCode:  code,
		ElapsedMs: time.Since(start).Milliseconds(),
		Truncated: truncated,
	}, nil
}
