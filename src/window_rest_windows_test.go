package main

import (
	"testing"
	"time"
)

func TestWindowRest(t *testing.T) {
	for _, c := range []struct {
		iconic, covered, busy bool
		hidden                time.Duration
		want                  restState
	}{
		{false, false, false, 0, restAwake},
		{false, true, false, time.Second, restStill},
		{false, true, false, restLong, restTrimmed},
		{true, false, false, time.Second, restStill},
		{true, false, false, restShort, restAsleep},
		{true, false, true, time.Hour, restStill}, // un minuteur tourne
		{false, true, true, time.Hour, restStill},
	} {
		if got := restNext(c.iconic, c.covered, c.busy, c.hidden); got != c.want {
			t.Errorf("%+v → %v", c, got)
		}
	}
}
