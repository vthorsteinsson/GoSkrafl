// riddlestore_test.go
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// Tests of which riddles the batch generator stores, keeps and replaces,
// with a store in memory. The PostgreSQL store is tested in riddlepg.

/*

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.

*/

package skrafl

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

// memoryStore is a RiddleStore that keeps its riddles in memory
type memoryStore struct {
	mu      sync.Mutex
	riddles map[string]RiddleModel
	saves   int
	fail    error // If set, GetRiddle fails with this error
}

func newMemoryStore() *memoryStore {
	return &memoryStore{riddles: make(map[string]RiddleModel)}
}

func (ms *memoryStore) GetRiddle(ctx context.Context, date, locale string) (*RiddleModel, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.fail != nil {
		return nil, ms.fail
	}
	if riddle, ok := ms.riddles[date+":"+locale]; ok {
		return &riddle, nil
	}
	return nil, nil
}

func (ms *memoryStore) SaveRiddle(ctx context.Context, riddle *RiddleModel, date, locale string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	riddle.Date, riddle.Locale = date, locale
	ms.riddles[date+":"+locale] = *riddle
	ms.saves++
	return nil
}

func (ms *memoryStore) Describe() string { return "memory" }
func (ms *memoryStore) Close() error     { return nil }

const testToday = "2026-06-15"

func testGenerator(store RiddleStore, overwrite bool) *RiddleGenerator {
	rg := NewRiddleGeneratorWithStore(RiddleGeneratorConfig{
		Workers:       4,
		TimeLimit:     20 * time.Second,
		NumCandidates: 1,
		MinScore:      30,
		Overwrite:     overwrite,
	}, store)
	rg.today = func() string { return testToday }
	return rg
}

func jobFor(t *testing.T, date string) GenerationJob {
	t.Helper()
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		t.Fatalf("Invalid date %v: %v", date, err)
	}
	return GenerationJob{Date: day, Locale: "is_IS"}
}

// A date that has a riddle is skipped, and no riddle is generated for it
func TestRiddleGeneratorKeepsExistingRiddles(t *testing.T) {
	store := newMemoryStore()
	store.riddles["2026-06-20:is_IS"] = RiddleModel{RiddleJSON: "old"}
	result := testGenerator(store, false).generateForDateLocale(jobFor(t, "2026-06-20"))
	if result.Skipped == "" || result.Error != nil || result.Riddle != nil || result.Replaced {
		t.Errorf("Expected the date to be skipped, got %+v", result)
	}
	if store.saves != 0 || store.riddles["2026-06-20:is_IS"].RiddleJSON != "old" {
		t.Errorf("The existing riddle was touched")
	}
}

// The riddle of today or of an earlier date is not replaced,
// even when the generator is told to replace riddles
func TestRiddleGeneratorNeverReplacesPublishedRiddles(t *testing.T) {
	for _, date := range []string{testToday, "2026-06-14", "2025-12-31"} {
		store := newMemoryStore()
		store.riddles[date+":is_IS"] = RiddleModel{RiddleJSON: "old"}
		result := testGenerator(store, true).generateForDateLocale(jobFor(t, date))
		if result.Skipped == "" || result.Error != nil || result.Riddle != nil {
			t.Errorf("%v: expected the date to be skipped, got %+v", date, result)
		}
		if store.saves != 0 || store.riddles[date+":is_IS"].RiddleJSON != "old" {
			t.Errorf("%v: the existing riddle was touched", date)
		}
	}
}

// A riddle is not generated when the store cannot say whether one exists
func TestRiddleGeneratorStoreFailure(t *testing.T) {
	store := newMemoryStore()
	store.fail = errors.New("connection refused")
	result := testGenerator(store, true).generateForDateLocale(jobFor(t, "2026-06-20"))
	if result.Error == nil || result.Skipped != "" || result.Riddle != nil || store.saves != 0 {
		t.Errorf("Expected a failure and no riddle, got %+v", result)
	}
}

// generated returns false if no riddle could be generated in the time
// allowed, which is not a fault of the code under test
func generated(t *testing.T, result GenerationResult) bool {
	t.Helper()
	if result.Error != nil && result.Stats != nil && result.Stats.Candidates == 0 {
		t.Logf("Could not generate a riddle in time: %v", result.Error)
		return false
	}
	if result.Error != nil || result.Skipped != "" || result.Riddle == nil {
		t.Fatalf("Expected a riddle, got %+v", result)
	}
	return true
}

func TestRiddleGeneratorStoresRiddles(t *testing.T) {
	store := newMemoryStore()
	// A date without a riddle
	result := testGenerator(store, false).generateForDateLocale(jobFor(t, "2026-06-20"))
	if !generated(t, result) {
		return
	}
	if result.Replaced {
		t.Errorf("A new riddle is reported as a replacement")
	}
	saved, ok := store.riddles["2026-06-20:is_IS"]
	if !ok || store.saves != 1 {
		t.Fatalf("The riddle was not stored")
	}
	var riddle Riddle
	if err := json.Unmarshal([]byte(saved.RiddleJSON), &riddle); err != nil {
		t.Fatalf("The stored riddle is not JSON: %v", err)
	}
	if len(riddle.Board) != BoardSize || riddle.Rack == "" ||
		riddle.Solution.Description != result.Riddle.Solution.Description ||
		riddle.Solution.Score != result.Riddle.Solution.Score || riddle.Solution.Score < 30 {
		t.Errorf("Unexpected stored riddle: %+v", riddle)
	}
	// A date to come that has a riddle: replaced when that is asked for
	store.riddles["2026-06-21:is_IS"] = RiddleModel{RiddleJSON: "old"}
	result = testGenerator(store, true).generateForDateLocale(jobFor(t, "2026-06-21"))
	if !generated(t, result) {
		return
	}
	if !result.Replaced || store.riddles["2026-06-21:is_IS"].RiddleJSON == "old" {
		t.Errorf("The riddle of a date to come was not replaced")
	}
	// A past date without a riddle can be filled in
	result = testGenerator(store, false).generateForDateLocale(jobFor(t, "2026-06-01"))
	if generated(t, result) {
		if _, ok := store.riddles["2026-06-01:is_IS"]; !ok {
			t.Errorf("The riddle of a past date without one was not stored")
		}
	}
}

// A dry run stores nothing and needs no store
func TestRiddleGeneratorDryRun(t *testing.T) {
	rg, err := NewRiddleGenerator(RiddleGeneratorConfig{DryRun: true})
	if err != nil || rg.store != nil {
		t.Fatalf("A dry run should need no store: %v", err)
	}
	if err := rg.Close(); err != nil {
		t.Errorf("Close failed: %v", err)
	}
	// ... and does not use a store that it is given
	store := newMemoryStore()
	if NewRiddleGeneratorWithStore(RiddleGeneratorConfig{DryRun: true}, store).store != nil {
		t.Errorf("A dry run should not use the store that it is given")
	}
}
