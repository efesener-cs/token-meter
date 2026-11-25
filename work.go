package main

import "time"

type workInterval struct {
	start time.Time
	end   time.Time
}

func closedWork(event record, start time.Time) workInterval {
	end := event.Timestamp
	if end.IsZero() {
		return workInterval{}
	}
	if start.IsZero() {
		if event.Payload.DurationMS > 0 && event.Payload.DurationMS <= (1<<63-1)/int64(time.Millisecond) {
			start = end.Add(-time.Duration(event.Payload.DurationMS) * time.Millisecond)
		} else if event.Payload.StartedAt > 0 {
			start = time.Unix(event.Payload.StartedAt, 0)
		}
	}
	return workInterval{start: start, end: end}
}

// Intervals arrive in start-time order. Add only time after the last covered
// instant so parallel work and copied rollout records count once.
func workSeconds(intervals []workInterval, from, until time.Time) int64 {
	coveredUntil := from
	var duration time.Duration
	for _, interval := range intervals {
		if !interval.start.Before(until) {
			break
		}
		start, end := interval.start, interval.end
		if start.Before(coveredUntil) {
			start = coveredUntil
		}
		if end.After(until) {
			end = until
		}
		if end.After(start) {
			duration += end.Sub(start)
			coveredUntil = end
		}
	}
	return int64(duration / time.Second)
}
