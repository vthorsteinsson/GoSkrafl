// server_test.go
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// Tests for the answers of the /moves endpoint to malformed boards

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
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMovesRequestBoardErrors(t *testing.T) {
	cases := []struct {
		spoil func(*MovesRequest)
		body  string
	}{
		{
			func(req *MovesRequest) { req.Board = req.Board[1:] },
			"Invalid board. Must be 15 rows.\n\n",
		},
		{
			func(req *MovesRequest) { req.Board[3] = "......" },
			"Invalid board row (#3). Must be 15 characters long.\n\n",
		},
		{
			func(req *MovesRequest) { req.Board[7] = ".....hestcr...." },
			"Invalid letter 'c' at 7,9.\n\n",
		},
		{
			func(req *MovesRequest) { req.Board[7] = "hestur........." },
			"The start square must be occupied.\n\n",
		},
	}
	for _, c := range cases {
		req := icelandicMovesRequest("")
		c.spoil(&req)
		w := httptest.NewRecorder()
		HandleMovesRequest(w, req)
		if w.Code != http.StatusBadRequest || w.Body.String() != c.body {
			t.Errorf("Expected status 400 and %q, got %v and %q", c.body, w.Code, w.Body.String())
		}
	}
	// A blank tile on the board is given as an uppercase letter
	req := icelandicMovesRequest("")
	req.Board[7] = ".....hEstur...."
	if code, _, _ := movesFor(t, req); code != http.StatusOK {
		t.Errorf("A board with a blank tile was refused: status %v", code)
	}
}
