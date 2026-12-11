package servicehub

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"time"
)

var execTimeout = 60 * time.Second

func decodeBody(r ioReader, v any) error {
	dec := json.NewDecoder(r)
	return dec.Decode(v)
}

type ioReader interface {
	Read(p []byte) (int, error)
}

var errBadPath = errors.New("bad path")

// handleExec runs a command (argv only, no shell) and captures output.
func (h *Hub) handleExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Argv []string `json:"argv"`
	}
	if err := json.NewDecoder(h.limitBodyRead(r)).Decode(&req); err != nil || len(req.Argv) == 0 {
		h.writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	cmd := exec.Command(req.Argv[0], req.Argv[1:]...)
	stdout := &cappedBuffer{max: h.cfg.MaxBody}
	stderr := &cappedBuffer{max: h.cfg.MaxBody}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	timer := time.AfterFunc(execTimeout, func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	})
	defer timer.Stop()
	err := cmd.Run()
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exit = ee.ExitCode()
		} else {
			stderr.Write([]byte(err.Error()))
			exit = 127
		}
	}
	h.writeJSON(w, http.StatusOK, map[string]any{
		"stdout_b64": base64.StdEncoding.EncodeToString(stdout.Bytes()),
		"stderr_b64": base64.StdEncoding.EncodeToString(stderr.Bytes()),
		"exit_code":  exit,
		"truncated":  stdout.truncated || stderr.truncated,
	})
}

// cappedBuffer keeps at most max bytes and discards the rest, so a verbose
// command cannot exhaust the agent's memory.
type cappedBuffer struct {
	buf       bytes.Buffer
	max       int64
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if room := c.max - int64(c.buf.Len()); room > 0 {
		if int64(len(p)) > room {
			c.truncated = true
			p = p[:room]
		}
		c.buf.Write(p)
	} else if len(p) > 0 {
		c.truncated = true
	}
	return n, nil
}

func (c *cappedBuffer) Bytes() []byte { return c.buf.Bytes() }
