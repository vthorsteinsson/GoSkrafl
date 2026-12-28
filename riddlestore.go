// riddlestore.go
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// This file defines where generated riddles are stored. DatastoreClient
// (datastore.go) is one such store, and the riddlepg package has the one
// that the Netskrafl backends read: the riddles table in PostgreSQL.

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

import "context"

// RiddleStore is a place where riddles are kept, by date and locale
type RiddleStore interface {
	// GetRiddle returns the riddle of a date and locale,
	// or nil if there is none
	GetRiddle(ctx context.Context, date, locale string) (*RiddleModel, error)
	// SaveRiddle stores a riddle under a date and locale,
	// replacing the riddle that may be there
	SaveRiddle(ctx context.Context, riddle *RiddleModel, date, locale string) error
	// Describe says where the riddles are stored, for the user to read
	Describe() string
	Close() error
}
