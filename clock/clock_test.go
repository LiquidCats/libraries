package clock_test

import (
	"testing"
	"time"

	"github.com/LiquidCats/libraries/clock"
)

func TestClock_RoundToClosest(t *testing.T) {
	t.Parallel()

	at := func(day, hour, minute, sec int) time.Time {
		return time.Date(2026, time.March, day, hour, minute, sec, 0, time.UTC)
	}

	tests := []struct {
		name   string
		in     time.Time
		bucket clock.TimeBucket
		want   time.Time
	}{
		{"1min down", at(1, 12, 3, 29), clock.Bucket1Min, at(1, 12, 3, 0)},
		{"1min halfway up", at(1, 12, 3, 30), clock.Bucket1Min, at(1, 12, 4, 0)},
		{"5min down", at(1, 12, 2, 29), clock.Bucket5Min, at(1, 12, 0, 0)},
		{"5min halfway up", at(1, 12, 2, 30), clock.Bucket5Min, at(1, 12, 5, 0)},
		{"10min up", at(1, 12, 6, 0), clock.Bucket10Min, at(1, 12, 10, 0)},
		{"15min down", at(1, 12, 22, 0), clock.Bucket15Min, at(1, 12, 15, 0)},
		{"30min up", at(1, 12, 46, 0), clock.Bucket30Min, at(1, 13, 0, 0)},
		{"on boundary", at(1, 12, 30, 0), clock.Bucket30Min, at(1, 12, 30, 0)},
		{"past midnight", at(1, 23, 58, 0), clock.Bucket5Min, at(2, 0, 0, 0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c clock.Clock
			if got := c.RoundToClosest(tt.in, tt.bucket); !got.Equal(tt.want) {
				t.Errorf("RoundToClosest(%s) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}
