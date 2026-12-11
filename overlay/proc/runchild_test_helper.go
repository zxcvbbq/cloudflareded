//go:build linux

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

// runChild forks a child process with extra env and waits for it.
func runChild(path string, env map[string]string) (int, error) {
	cmd := exec.Command(path)
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

var _ = syscall.ForkExec
