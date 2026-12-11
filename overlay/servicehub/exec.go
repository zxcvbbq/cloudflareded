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
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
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
			stderr.WriteString(err.Error())
			exit = 127
		}
	}
	h.writeJSON(w, http.StatusOK, map[string]any{
		"stdout_b64": base64.StdEncoding.EncodeToString(capOut(stdout.Bytes(), h.cfg.MaxBody)),
		"stderr_b64": base64.StdEncoding.EncodeToString(capOut(stderr.Bytes(), h.cfg.MaxBody)),
		"exit_code":  exit,
	})
}

func capOut(b []byte, max int64) []byte {
	if int64(len(b)) > max {
		return b[:max]
	}
	return b
}
