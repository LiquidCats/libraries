package clock_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/LiquidCats/libraries/clock"
)

func TestClock_Round(t *testing.T) {
	t.Parallel()

	at := func(day, hour, minute, sec int) time.Time {
		return time.Date(2026, time.March, day, hour, minute, sec, 0, time.UTC)
	}

	tests := []struct {
		name string
		in   time.Time
		d    time.Duration
		want time.Time
	}{
		{"1min down", at(1, 12, 3, 29), time.Minute, at(1, 12, 3, 0)},
		{"1min halfway up", at(1, 12, 3, 30), time.Minute, at(1, 12, 4, 0)},
		{"5min down", at(1, 12, 2, 29), 5 * time.Minute, at(1, 12, 0, 0)},
		{"5min halfway up", at(1, 12, 2, 30), 5 * time.Minute, at(1, 12, 5, 0)},
		{"30min up", at(1, 12, 46, 0), 30 * time.Minute, at(1, 13, 0, 0)},
		{"on boundary", at(1, 12, 30, 0), 30 * time.Minute, at(1, 12, 30, 0)},
		{"past midnight", at(1, 23, 58, 0), 5 * time.Minute, at(2, 0, 0, 0)},
		{"zero duration unchanged", at(1, 12, 3, 29), 0, at(1, 12, 3, 29)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c clock.Clock
			if got := c.Round(tt.in, tt.d); !got.Equal(tt.want) {
				t.Errorf("Round(%s, %s) = %s, want %s", tt.in, tt.d, got, tt.want)
			}
		})
	}
}

// synctest freezes time, so exact comparisons are safe.
func TestClock_CurrentTime(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var c clock.Clock

		start := time.Now()
		time.Sleep(3 * time.Minute)

		if got, want := c.Now(), start.Add(3*time.Minute); !got.Equal(want) {
			t.Errorf("Now() = %s, want %s", got, want)
		}

		if got, want := c.Since(start), 3*time.Minute; got != want {
			t.Errorf("Since() = %s, want %s", got, want)
		}

		// The fake clock starts at midnight UTC, so 00:03 rounds up to 00:05.
		if got, want := c.RoundNow(5*time.Minute), start.Add(5*time.Minute); !got.Equal(want) {
			t.Errorf("RoundNow() = %s, want %s", got, want)
		}
	})
}
