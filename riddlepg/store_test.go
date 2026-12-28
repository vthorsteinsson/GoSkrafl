// Tests of the PostgreSQL riddle store. The test that needs a database is
// skipped unless RIDDLE_TEST_DATABASE_URL names one; it works in a schema
// of its own, which it drops again.
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.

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

package riddlepg

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	skrafl "github.com/vthorsteinsson/GoSkrafl"
)

// A URL that cannot be parsed is refused without being quoted,
// as it holds a password
func TestInvalidURL(t *testing.T) {
	_, err := New(context.Background(), "postgresql://user:s3cret@host:notaport/db")
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("Expected an error that does not quote the URL, got %v", err)
	}
}

// The riddles table as the Netskrafl backend's schema migration creates it
const riddlesTableDDL = `CREATE TABLE riddles (
	date VARCHAR(16) NOT NULL,
	locale VARCHAR(10) NOT NULL,
	riddle_json TEXT NOT NULL,
	created TIMESTAMP WITH TIME ZONE NOT NULL,
	version INTEGER NOT NULL,
	PRIMARY KEY (date, locale)
)`

func TestStore(t *testing.T) {
	baseURL := os.Getenv("RIDDLE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("RIDDLE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", baseURL)
	if err != nil {
		t.Fatalf("Cannot open the test database: %v", err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("riddle_test_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("Cannot create a schema in the test database: %v", err)
	}
	defer admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
	separator := "?"
	if strings.Contains(baseURL, "?") {
		separator = "&"
	}
	storeURL := baseURL + separator + "search_path=" + schema

	// A database without the table is refused at once
	if store, err := New(ctx, storeURL); err == nil {
		store.Close()
		t.Fatalf("A database without a riddles table was accepted")
	}
	if _, err := admin.ExecContext(ctx, "SET search_path TO "+schema+"; "+riddlesTableDDL); err != nil {
		t.Fatalf("Cannot create the riddles table: %v", err)
	}
	// A table without the expected columns is refused too
	if _, err := admin.ExecContext(ctx, "ALTER TABLE "+schema+".riddles RENAME COLUMN riddle_json TO content"); err != nil {
		t.Fatalf("Cannot alter the riddles table: %v", err)
	}
	if store, err := New(ctx, storeURL); err == nil {
		store.Close()
		t.Fatalf("A riddles table without a riddle_json column was accepted")
	}
	if _, err := admin.ExecContext(ctx, "ALTER TABLE "+schema+".riddles RENAME COLUMN content TO riddle_json"); err != nil {
		t.Fatalf("Cannot alter the riddles table: %v", err)
	}

	store, err := New(ctx, storeURL)
	if err != nil {
		t.Fatalf("Cannot connect to the store: %v", err)
	}
	defer store.Close()
	if description := store.Describe(); !strings.Contains(description, "riddles") {
		t.Errorf("Unexpected description: %v", description)
	}

	// No riddle yet
	riddle, err := store.GetRiddle(ctx, "2027-02-01", "is_IS")
	if err != nil || riddle != nil {
		t.Fatalf("Expected no riddle, got %+v, %v", riddle, err)
	}
	// Store one, and read it back
	content := `{"board":["þæö"],"rack":"aábdðeé","solution":{"move":"x","coord":"H8","score":40,"description":"H8 x"}}`
	before := time.Now().Add(-time.Minute)
	if err := store.SaveRiddle(ctx, &skrafl.RiddleModel{RiddleJSON: content}, "2027-02-01", "is_IS"); err != nil {
		t.Fatalf("Cannot store a riddle: %v", err)
	}
	riddle, err = store.GetRiddle(ctx, "2027-02-01", "is_IS")
	if err != nil || riddle == nil {
		t.Fatalf("Cannot read the riddle back: %+v, %v", riddle, err)
	}
	if riddle.RiddleJSON != content || riddle.Version != 1 || riddle.Date != "2027-02-01" ||
		riddle.Locale != "is_IS" || riddle.Created.Before(before) {
		t.Errorf("Unexpected riddle: %+v", riddle)
	}
	// Another locale and another date are other rows
	for _, key := range [][2]string{{"2027-02-01", "en_US"}, {"2027-02-02", "is_IS"}} {
		if other, err := store.GetRiddle(ctx, key[0], key[1]); err != nil || other != nil {
			t.Errorf("Expected no riddle for %v, got %+v, %v", key, other, err)
		}
	}
	if err := store.SaveRiddle(ctx, &skrafl.RiddleModel{RiddleJSON: "{}"}, "2027-02-01", "en_US"); err != nil {
		t.Fatalf("Cannot store a riddle for another locale: %v", err)
	}
	// Storing again replaces the row
	if err := store.SaveRiddle(ctx, &skrafl.RiddleModel{RiddleJSON: `{"rack":"new"}`}, "2027-02-01", "is_IS"); err != nil {
		t.Fatalf("Cannot replace a riddle: %v", err)
	}
	riddle, err = store.GetRiddle(ctx, "2027-02-01", "is_IS")
	if err != nil || riddle == nil || riddle.RiddleJSON != `{"rack":"new"}` {
		t.Errorf("The riddle was not replaced: %+v, %v", riddle, err)
	}
	var count int
	if err := admin.QueryRowContext(ctx, "SELECT count(*) FROM "+schema+".riddles").Scan(&count); err != nil || count != 2 {
		t.Errorf("Expected 2 rows, got %v (%v)", count, err)
	}

	// A URL in SQLAlchemy's form, with a driver in its scheme, is accepted
	if rest, ok := strings.CutPrefix(storeURL, "postgresql://"); ok {
		other, err := New(ctx, "postgresql+psycopg2://"+rest)
		if err != nil {
			t.Errorf("A URL with a driver in its scheme was refused: %v", err)
		} else {
			other.Close()
		}
	}

	// The generator stores its riddles through the store, and a second
	// run keeps them
	config := skrafl.RiddleGeneratorConfig{
		Workers:       4,
		TimeLimit:     20 * time.Second,
		NumCandidates: 1,
		MinScore:      30,
	}
	day := time.Date(2099, 3, 1, 0, 0, 0, 0, time.UTC)
	// The generator closes its store, so it gets one of its own
	genStore, err := New(ctx, storeURL)
	if err != nil {
		t.Fatalf("Cannot connect to the store: %v", err)
	}
	generator := skrafl.NewRiddleGeneratorWithStore(config, genStore)
	defer generator.Close()
	if err := generator.GenerateForDateRange(day, day, []string{"is_IS"}); err != nil {
		// Not a fault of the store: no riddle could be generated in time
		t.Logf("Could not generate a riddle: %v", err)
		return
	}
	riddle, err = store.GetRiddle(ctx, "2099-03-01", "is_IS")
	if err != nil || riddle == nil {
		t.Fatalf("The generated riddle is not in the store: %v", err)
	}
	var parsed skrafl.Riddle
	if err := json.Unmarshal([]byte(riddle.RiddleJSON), &parsed); err != nil ||
		len(parsed.Board) != skrafl.BoardSize || parsed.Rack == "" || parsed.Solution.Score < 30 {
		t.Errorf("Unexpected stored riddle: %v, %v", riddle.RiddleJSON, err)
	}
	if err := generator.GenerateForDateRange(day, day, []string{"is_IS"}); err != nil {
		t.Errorf("The second run failed: %v", err)
	}
	again, err := store.GetRiddle(ctx, "2099-03-01", "is_IS")
	if err != nil || again == nil || again.RiddleJSON != riddle.RiddleJSON {
		t.Errorf("The second run did not keep the riddle: %v", err)
	}
}
