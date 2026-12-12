package tunnel

import (
	"errors"
	"testing"
	"time"
)

func TestSupervisorRetriesUntilSuccess(t *testing.T) {
	old := supervisorBackoffBase
	supervisorBackoffBase = 10 * time.Millisecond
	t.Cleanup(func() { supervisorBackoffBase = old })
	calls := 0
	run := func() error {
		calls++
		if calls < 3 {
			return errors.New("provisioning failed")
		}
		// Success stays "running" until the stop channel closes.
		<-time.After(50 * time.Millisecond)
		return nil
	}
	stop := make(chan struct{})
	go func() { time.Sleep(500 * time.Millisecond); close(stop) }()
	start := time.Now()
	superviseTunnel(run, stop)
	if calls < 3 {
		t.Fatalf("calls = %d, want >= 3", calls)
	}
	if time.Since(start) < 20*time.Millisecond {
		t.Fatal("backoff not applied")
	}
}

func TestSupervisorStopsOnSignal(t *testing.T) {
	stop := make(chan struct{})
	close(stop)
	calls := 0
	start := time.Now()
	superviseTunnel(func() error { calls++; return errors.New("x") }, stop)
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (stopped after signal)", calls)
	}
	if time.Since(start) > time.Second {
		t.Fatal("did not exit promptly on signal")
	}
}

func TestSupervisorRerunsAfterCleanReturn(t *testing.T) {
	// Tunnel ends (e.g. edge connection lost) without a signal: must rerun.
	old := supervisorBackoffBase
	supervisorBackoffBase = 10 * time.Millisecond
	t.Cleanup(func() { supervisorBackoffBase = old })
	calls := 0
	stop := make(chan struct{})
	go func() { time.Sleep(300 * time.Millisecond); close(stop) }()
	superviseTunnel(func() error {
		calls++
		select {
		case <-stop:
			return errAgentStopped
		default:
			return nil // clean return = connection dropped
		}
	}, stop)
	if calls < 2 {
		t.Fatalf("calls = %d, want >= 2 (reconnected)", calls)
	}
}

func TestSupervisorSurvivesPanic(t *testing.T) {
	old := supervisorBackoffBase
	supervisorBackoffBase = time.Millisecond
	t.Cleanup(func() { supervisorBackoffBase = old })

	calls := 0
	stop := make(chan struct{})
	go func() { time.Sleep(200 * time.Millisecond); close(stop) }()
	superviseTunnel(func() error {
		calls++
		if calls == 1 {
			panic("boom")
		}
		return nil
	}, stop)
	if calls < 2 {
		t.Fatalf("calls = %d, agent did not survive panic", calls)
	}
}

// A round that stayed up for a while must reset the backoff: only a tunnel
// that never comes up should escalate to minutes between retries.
func TestSupervisorResetsBackoffAfterStableRound(t *testing.T) {
	oldBase, oldStable := supervisorBackoffBase, supervisorStableRound
	supervisorBackoffBase = 10 * time.Millisecond
	supervisorStableRound = 5 * time.Millisecond
	t.Cleanup(func() { supervisorBackoffBase, supervisorStableRound = oldBase, oldStable })

	calls := 0
	stop := make(chan struct{})
	go func() { time.Sleep(300 * time.Millisecond); close(stop) }()
	superviseTunnel(func() error {
		calls++
		time.Sleep(10 * time.Millisecond) // every round counts as stable
		return errors.New("connection dropped")
	}, stop)
	// Doubling from 10ms would fit ~5 rounds in this window, a reset fits ~15.
	if calls < 10 {
		t.Fatalf("calls = %d in 300ms, backoff was not reset", calls)
	}
}
