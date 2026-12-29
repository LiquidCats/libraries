package clock

import "time"

type Clock struct {
}

func (c *Clock) Now() time.Time {
	return time.Now()
}

func (c *Clock) Since(t time.Time) time.Duration {
	return time.Since(t)
}

// RoundToClosest rounds t to the closest bucket boundary; halfway rounds up.
func (c *Clock) Round(t time.Time, d time.Duration) time.Time {
	return t.Round(d)
}

func (c *Clock) RoundNow(d time.Duration) time.Time {
	return c.Round(c.Now(), d)
}
