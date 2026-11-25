package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type usage struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Write  int64 `json:"cache_write_input_tokens"`
	Output int64 `json:"output_tokens"`
	Total  int64 `json:"total_tokens"`
}

func (u usage) add(v usage) usage {
	return usage{u.Input + v.Input, u.Cached + v.Cached, u.Write + v.Write, u.Output + v.Output, u.Total + v.Total}
}

func (u usage) since(v usage) usage {
	return usage{u.Input - v.Input, u.Cached - v.Cached, u.Write - v.Write, u.Output - v.Output, u.Total - v.Total}
}

func (u usage) valid() bool {
	return u.Input >= 0 && u.Cached >= 0 && u.Write >= 0 && u.Output >= 0 &&
		u.Total >= 0 && u.Cached <= u.Input && u.Write <= u.Input-u.Cached
}

type totals struct {
	usage
	EstimatedUSD   float64 `json:"estimated_usd"`
	UnpricedTokens int64   `json:"unpriced_tokens"`
}

func (t *totals) add(tokens usage, cost float64, priced bool) {
	t.usage = t.usage.add(tokens)
	t.EstimatedUSD += cost
	if !priced {
		t.UnpricedTokens += tokens.Total
	}
}

type modelUsage struct {
	Model string `json:"model"`
	totals
}

type period struct {
	totals
	WorkSeconds int64        `json:"work_seconds"`
	Models      []modelUsage `json:"models"`
}

type snapshot struct {
	Today   period `json:"today"`
	Week    period `json:"week"`
	All     period `json:"all"`
	Files   int    `json:"rollout_files"`
	Skipped int    `json:"skipped_records"`
}

type record struct {
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Type       string `json:"type"`
		Model      string `json:"model"`
		TurnID     string `json:"turn_id"`
		StartedAt  int64  `json:"started_at"`
		DurationMS int64  `json:"duration_ms"`
		Info       *struct {
			Total *usage `json:"total_token_usage"`
			Last  *usage `json:"last_token_usage"`
		} `json:"info"`
	} `json:"payload"`
	Type string `json:"type"`
}

type eventKey struct {
	Time  int64
	Total usage
	Last  usage
}

type accumulator map[string]*modelUsage

func (a accumulator) add(model string, tokens usage, cost float64, priced bool) {
	if a[model] == nil {
		a[model] = &modelUsage{Model: model}
	}
	a[model].add(tokens, cost, priced)
}

func (a accumulator) result() period {
	result := period{Models: make([]modelUsage, 0, len(a))}
	for _, model := range a {
		result.Models = append(result.Models, *model)
	}
	sort.Slice(result.Models, func(i, j int) bool {
		left, right := result.Models[i], result.Models[j]
		if left.Total == right.Total {
			return left.Model < right.Model
		}
		return left.Total > right.Total
	})
	for _, model := range result.Models {
		result.usage = result.usage.add(model.usage)
		result.EstimatedUSD += model.EstimatedUSD
		result.UnpricedTokens += model.UnpricedTokens
	}
	return result
}

func summarize(root string, now time.Time) (snapshot, error) {
	report := snapshot{}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return report, fmt.Errorf("open Codex data directory: %w", err)
	}
	if !rootInfo.IsDir() {
		return report, fmt.Errorf("Codex data path is not a directory: %s", root)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	week := today.AddDate(0, 0, -6)
	tomorrow := today.AddDate(0, 0, 1)
	byToday, byWeek, byAll := accumulator{}, accumulator{}, accumulator{}
	seen := make(map[eventKey]struct{})
	var work []workInterval

	for _, dir := range []string{"sessions", "archived_sessions"} {
		parent := filepath.Join(root, dir)
		err := filepath.WalkDir(parent, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if !entry.Type().IsRegular() || filepath.Ext(path) != ".jsonl" {
				return nil
			}
			skipped, err := scanRollout(path, func(stamp time.Time, model string, tokens usage, key eventKey) {
				if _, exists := seen[key]; exists && !stamp.IsZero() {
					return
				}
				seen[key] = struct{}{}
				cost, priced := estimate(model, tokens, key.Last.Total == 0 || key.Last == tokens)
				byAll.add(model, tokens, cost, priced)
				if !stamp.Before(week) && stamp.Before(tomorrow) {
					byWeek.add(model, tokens, cost, priced)
					if !stamp.Before(today) {
						byToday.add(model, tokens, cost, priced)
					}
				}
			}, func(interval workInterval) {
				work = append(work, interval)
			})
			if errors.Is(err, fs.ErrNotExist) {
				return nil // An open session may have been archived during the walk.
			}
			if err != nil {
				return fmt.Errorf("read rollout %s: %w", entry.Name(), err)
			}
			report.Files++
			report.Skipped += skipped
			return nil
		})
		if err != nil {
			return report, err
		}
	}

	report.Today, report.Week, report.All = byToday.result(), byWeek.result(), byAll.result()
	sort.Slice(work, func(i, j int) bool { return work[i].start.Before(work[j].start) })
	report.Today.WorkSeconds = workSeconds(work, today, now)
	report.Week.WorkSeconds = workSeconds(work, week, now)
	report.All.WorkSeconds = workSeconds(work, time.Time{}, now)
	return report, nil
}

var recordMarkers = [][]byte{
	[]byte(`"turn_context"`),
	[]byte(`"task_started"`),
	[]byte(`"task_complete"`),
	[]byte(`"turn_aborted"`),
	[]byte(`"token_count"`),
}

func relevantRecord(line []byte) bool {
	for _, marker := range recordMarkers {
		if bytes.Contains(line, marker) {
			return true
		}
	}
	return false
}

func scanRollout(path string, visitUsage func(time.Time, string, usage, eventKey), visitWork func(workInterval)) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 128*1024)
	var previous usage
	model := "Unknown model"
	starts := make(map[string]time.Time)
	skipped := 0
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			if relevantRecord(line) {
				// Large context records can contain instructions before their model field.
				full := append([]byte(nil), line...)
				for errors.Is(err, bufio.ErrBufferFull) && len(full) < 8*1024*1024 {
					line, err = reader.ReadSlice('\n')
					full = append(full, line...)
				}
				line = full
				if errors.Is(err, bufio.ErrBufferFull) {
					skipped++
				}
			}
			if errors.Is(err, bufio.ErrBufferFull) {
				for errors.Is(err, bufio.ErrBufferFull) {
					_, err = reader.ReadSlice('\n')
				}
				line = nil
			}
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return skipped, err
		}

		if relevantRecord(line) {
			var event record
			if json.Unmarshal(line, &event) != nil {
				if err == nil {
					skipped++
				}
			} else if event.Type == "turn_context" || (event.Type == "event_msg" && event.Payload.Type == "task_started") {
				if event.Type == "event_msg" && event.Payload.TurnID != "" && !event.Timestamp.IsZero() {
					starts[event.Payload.TurnID] = event.Timestamp
				}
				if event.Payload.Model != "" {
					model = event.Payload.Model
				} else if event.Type == "event_msg" {
					model = "Unknown model"
				}
			} else if event.Type == "event_msg" && (event.Payload.Type == "task_complete" || event.Payload.Type == "turn_aborted") {
				interval := closedWork(event, starts[event.Payload.TurnID])
				delete(starts, event.Payload.TurnID)
				if !interval.start.IsZero() && interval.end.After(interval.start) {
					visitWork(interval)
				}
			} else if event.Type == "event_msg" && event.Payload.Type == "token_count" && event.Payload.Info != nil {
				info := event.Payload.Info
				if info.Total == nil || !info.Total.valid() {
					skipped++
				} else {
					total := *info.Total
					delta := total.since(previous)
					if !delta.valid() {
						delta = total
					}
					previous = total
					if delta.Total > 0 {
						key := eventKey{Time: event.Timestamp.UnixNano(), Total: total}
						if info.Last != nil {
							key.Last = *info.Last
						}
						visitUsage(event.Timestamp, model, delta, key)
					}
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return skipped, nil
		}
	}
}
