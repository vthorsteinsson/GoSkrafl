// Package riddlepg stores generated riddles in PostgreSQL, in the riddles
// table of a Netskrafl backend's database, which is where the backends
// read their riddles. It is a package of its own so that the programs
// that do not store riddles, the moves server among them, do not carry
// a database driver.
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
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // The "pgx" driver of database/sql
	skrafl "github.com/vthorsteinsson/GoSkrafl"
)

// Store is a skrafl.RiddleStore
var _ skrafl.RiddleStore = (*Store)(nil)

// The time allowed for a single statement
const postgresTimeout = 15 * time.Second

// Store keeps riddles in the riddles table of a Netskrafl
// backend's PostgreSQL database: one row per date and locale, with the
// riddle as JSON text, which is where the backend reads its riddles
type Store struct {
	db          *sql.DB
	description string
}

// A SQLAlchemy URL may name a driver in its scheme (postgresql+psycopg2://)
var sqlAlchemyDriver = regexp.MustCompile(`^(postgres(?:ql)?)\+[a-z0-9_]+://`)

// New connects to the database of a connection URL
// (postgresql://user:password@host:port/database?sslmode=require) and
// checks that it has a riddles table with the expected columns
func New(ctx context.Context, databaseURL string) (*Store, error) {
	databaseURL = sqlAlchemyDriver.ReplaceAllString(databaseURL, "$1://")
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		// The error of the parser can quote the URL, password included
		return nil, errors.New("the database URL is not a valid PostgreSQL connection URL")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, errors.New("cannot use the database URL")
	}
	// The generator saves a riddle now and then: two connections are plenty
	db.SetMaxOpenConns(2)
	store := &Store{
		db: db,
		description: fmt.Sprintf("PostgreSQL database %q on %v:%v (user %v), table riddles",
			config.Database, config.Host, config.Port, config.User),
	}
	ctx, cancel := context.WithTimeout(ctx, postgresTimeout)
	defer cancel()
	// Fail now, not after the first riddle has been generated, if this
	// is not a database of the Netskrafl backend
	rows, err := db.QueryContext(ctx,
		"SELECT date, locale, riddle_json, created, version FROM riddles LIMIT 0")
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("cannot use the riddles table of %v: %w", store.description, err)
	}
	rows.Close()
	return store, nil
}

// Describe says which database the riddles are stored in, without its password
func (s *Store) Describe() string {
	return s.description
}

// Close closes the connections to the database
func (s *Store) Close() error {
	return s.db.Close()
}

// GetRiddle retrieves the riddle of a date and locale, or nil if there is none
func (s *Store) GetRiddle(ctx context.Context, date, locale string) (*skrafl.RiddleModel, error) {
	ctx, cancel := context.WithTimeout(ctx, postgresTimeout)
	defer cancel()
	riddle := &skrafl.RiddleModel{Date: date, Locale: locale}
	err := s.db.QueryRowContext(ctx,
		"SELECT riddle_json, created, version FROM riddles WHERE date = $1 AND locale = $2",
		date, locale,
	).Scan(&riddle.RiddleJSON, &riddle.Created, &riddle.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // Not found is not an error
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get riddle %s:%s: %w", date, locale, err)
	}
	return riddle, nil
}

// SaveRiddle stores a riddle as the row of its date and locale,
// replacing the row that may be there
func (s *Store) SaveRiddle(ctx context.Context, riddle *skrafl.RiddleModel, date, locale string) error {
	ctx, cancel := context.WithTimeout(ctx, postgresTimeout)
	defer cancel()
	// Set metadata
	riddle.Date = date
	riddle.Locale = locale
	riddle.Created = time.Now().UTC()
	riddle.Version = 1
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO riddles (date, locale, riddle_json, created, version)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (date, locale) DO UPDATE SET
			riddle_json = EXCLUDED.riddle_json,
			created = EXCLUDED.created,
			version = EXCLUDED.version`,
		date, locale, riddle.RiddleJSON, riddle.Created, riddle.Version,
	)
	if err != nil {
		return fmt.Errorf("failed to save riddle %s:%s: %w", date, locale, err)
	}
	return nil
}
