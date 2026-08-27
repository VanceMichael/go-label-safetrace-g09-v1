package domain

import (
	"fmt"
	"time"
)

type Clock struct{ Location *time.Location }

func NewClock(name string) (Clock, error) {
	location, err := time.LoadLocation(name)
	if err != nil {
		return Clock{}, fmt.Errorf("load timezone: %w", err)
	}
	return Clock{Location: location}, nil
}
func (c Clock) Now() time.Time {
	if c.Location == nil {
		return time.Now().UTC()
	}
	return time.Now().In(c.Location)
}
func (c Clock) UTC(value time.Time) time.Time { return value.In(time.UTC) }
func (c Clock) SameBusinessDay(a, b time.Time) bool {
	if c.Location == nil {
		c.Location = time.UTC
	}
	left := a.In(c.Location)
	right := b.In(c.Location)
	return left.Year() == right.Year() && left.YearDay() == right.YearDay()
}
func (c Clock) Window(start, end, now time.Time) bool { return !now.Before(start) && now.Before(end) }
func (c Clock) StartOfDay(value time.Time) time.Time {
	if c.Location == nil {
		c.Location = time.UTC
	}
	local := value.In(c.Location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, c.Location)
}
func (c Clock) EndOfDay(value time.Time) time.Time {
	return c.StartOfDay(value).Add(24*time.Hour - time.Nanosecond)
}
func (c Clock) Format(value time.Time) string { return c.UTC(value).Format(time.RFC3339Nano) }
func (c Clock) Parse(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.In(time.UTC), nil
}
