package jobaudit

import (
	"testing"
	"time"
)

func TestWindowTiesKeepTheFirstOffset(t *testing.T) {
	first := time.Unix(0, 0).UTC()
	second := first.In(time.FixedZone("east", 3600))
	if got := LaterWindow(first, second); got != first {
		t.Errorf("later window changed offset: %v", got)
	}
	w := RunWindow{Limit: 2}
	w.Observe("completed", "success", first)
	w.Observe("completed", "success", second)
	w.FullPage()
	if got := w.Start(); got != first {
		t.Errorf("oldest run changed offset: %v", got)
	}
}

func TestRunWindow(t *testing.T) {
	w := RunWindow{Limit: 2}
	old := time.Unix(2, 0)
	newer := old.Add(time.Second)
	if action := w.Observe("in_progress", "", old); !action.Unfinished || action.ReadJobs || action.Stop {
		t.Fatal(action)
	}
	if action := w.Observe("completed", "skipped", newer); action.Unfinished || action.ReadJobs || action.Stop {
		t.Fatal(action)
	}
	if action := w.Observe("", "cancelled", old); !action.ReadJobs || action.Stop {
		t.Fatal(action)
	}
	if !w.Start().IsZero() || w.More() {
		t.Fatal("complete short page unexpectedly truncated")
	}
	if a := w.Observe("completed", "success", newer); !a.Stop || !w.Start().Equal(old) {
		t.Fatal(a, w.Start())
	}
}

func TestFullPageAtLimitMightBeTruncated(t *testing.T) {
	w := RunWindow{Limit: 1}
	at := time.Unix(42, 0)
	a := w.Observe("completed", "timed_out", at)
	w.FullPage()
	if !a.ReadJobs || !w.Start().Equal(at) {
		t.Fatal(a, w.Start())
	}
}
