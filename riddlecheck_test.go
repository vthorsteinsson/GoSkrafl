// riddlecheck_test.go
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// Tests for the checking of stored riddles. The riddles are ones that
// have been played: a riddle that is still to come must not be given away.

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
	"encoding/json"
	"testing"
)

// The riddle of 2026-12-20: no blank, and a clear best move
func riddleThreytan() Riddle {
	return Riddle{
		Board: []string{
			"....b..h......ó",
			"..u.r..æt.....a",
			"..n.i.trékolinu",
			"..g.t..ð..gúm.s",
			".el.s.fa......n",
			".fa.k.u.......u",
			"vax.r.n........",
			"á.apalda.......",
			"u..l..á........",
			"ð..e..t........",
			"...i..u........",
			"...s..ð........",
			"...a...........",
			"...............",
			"...............",
		},
		Rack:     "nyatreþ",
		Solution: Solution{Description: "9G þreytan", Score: 98},
	}
}

// The riddle of 2026-10-14: the solution has two n's, one of them a blank,
// and scores the same whichever of the two squares the blank is on
func riddleOskunnar() Riddle {
	return Riddle{
		Board: []string{
			"ö..............",
			"f..............",
			"u.m............",
			"glatt..........",
			"a.r.ábóti.r....",
			"..g.......e....",
			"..l...pesós....",
			".Toxínum..k....",
			"þ.t.......i....",
			"agi.......n....",
			"káðir.....u....",
			"s..............",
			"ú..............",
			"ð..............",
			"aldafars.......",
		},
		Rack:     "nrak?us",
		Solution: Solution{Description: "A1 öskun?nar", Score: 98},
	}
}

// The riddle of 2026-12-14: the solution has two u's, one of them a blank,
// and scores less with the blank on the other square
func riddleVedunum() Riddle {
	return Riddle{
		Board: []string{
			"..............á",
			".........þunnir",
			"..............s",
			"..............e",
			".........ó....t",
			"....lýrs.x...fa",
			"......op.t...a.",
			"......kæruSömum",
			".......lé....te",
			".....braski..at",
			".....ó........i",
			".....n.stigarið",
			".....u.........",
			".....ð.........",
			"...............",
		},
		Rack:     "mevðnu?",
		Solution: Solution{Description: "O3 veðun?um", Score: 119},
	}
}

// The riddle of 2026-06-25, generated in April 2026. The verb gaslýsa
// came into the vocabulary in September 2026.
func riddleAuglysir() Riddle {
	return Riddle{
		Board: []string{
			".......p.......",
			".....l.æ.......",
			".....aflrimum..",
			".....u.u.......",
			".....n.........",
			".....ek........",
			"..nifta........",
			"...lénti.......",
			".....an........",
			".k...rengds....",
			".i..þ.s........",
			".r..r.k........",
			".fljótu........",
			".ð..t..........",
			"...útausið.....",
		},
		Rack:     "irgaýsl",
		Solution: Solution{Description: "12B auglýsir", Score: 84},
	}
}

func checkRiddle(t *testing.T, riddle Riddle) *RiddleCheck {
	t.Helper()
	check, err := CheckRiddle(&riddle, "is_IS", "standard")
	if err != nil {
		t.Fatalf("CheckRiddle failed: %v", err)
	}
	return check
}

func TestCheckRiddleSound(t *testing.T) {
	check := checkRiddle(t, riddleThreytan())
	if check.Verdict != RiddleOK || check.SolutionScore != 98 ||
		check.Best != "9G þreytan" || check.BestScore != 98 {
		t.Errorf("Expected a sound riddle, got %+v", check)
	}
	if check.NumMoves < 100 {
		t.Errorf("Expected hundreds of tile moves, got %v", check.NumMoves)
	}
}

// Moves that differ only in which tile is the blank are one play:
// they do not tie with one another
func TestCheckRiddleEqualBlankPlacements(t *testing.T) {
	check := checkRiddle(t, riddleOskunnar())
	if check.Verdict != RiddleOK || check.SolutionScore != 98 {
		t.Errorf("Expected a sound riddle, got %+v", check)
	}
	// The same holds when the other placement is the stored one
	riddle := riddleOskunnar()
	riddle.Solution.Description = "A1 ösku?nnar"
	check = checkRiddle(t, riddle)
	if check.Verdict != RiddleOK || check.SolutionScore != 98 {
		t.Errorf("Expected a sound riddle for the other placement, got %+v", check)
	}
}

// A solution that scores more with its blank on another square is beaten
func TestCheckRiddleBetterBlankPlacement(t *testing.T) {
	check := checkRiddle(t, riddleVedunum())
	if check.Verdict != RiddleOK || check.SolutionScore != 119 {
		t.Errorf("Expected a sound riddle, got %+v", check)
	}
	riddle := riddleVedunum()
	riddle.Solution = Solution{Description: "O3 veð?unum", Score: 117}
	check = checkRiddle(t, riddle)
	if check.Verdict != RiddleBeaten || check.SolutionScore != 117 ||
		check.Best != "O3 veðun?um" || check.BestScore != 119 {
		t.Errorf("Expected the solution to be beaten by its other blank placement, got %+v", check)
	}
}

// A word that entered the vocabulary after the riddle was generated
func TestCheckRiddleBeatenByNewWord(t *testing.T) {
	check := checkRiddle(t, riddleAuglysir())
	if check.Verdict != RiddleBeaten || check.SolutionScore != 84 ||
		check.Best != "11E gaslýsir" || check.BestScore != 110 {
		t.Errorf("Expected the solution to be beaten by gaslýsir, got %+v", check)
	}
}

func TestCheckRiddleScoreChanged(t *testing.T) {
	riddle := riddleThreytan()
	riddle.Solution.Score = 97
	check := checkRiddle(t, riddle)
	if check.Verdict != RiddleScoreChanged || check.SolutionScore != 98 {
		t.Errorf("Expected a changed score, got %+v", check)
	}
}

func TestCheckRiddleUnplayable(t *testing.T) {
	// A word that is not in the vocabulary
	riddle := riddleThreytan()
	riddle.Solution.Description = "9G þreytxn"
	check := checkRiddle(t, riddle)
	if check.Verdict != RiddleUnplayable || check.SolutionScore != 0 ||
		check.Best != "9G þreytan" || check.BestScore != 98 {
		t.Errorf("Expected an unplayable solution, got %+v", check)
	}
	// A valid word in a place where it cannot be played
	riddle = riddleThreytan()
	riddle.Solution.Description = "15A þreytan"
	check = checkRiddle(t, riddle)
	if check.Verdict != RiddleUnplayable {
		t.Errorf("Expected an unplayable solution, got %+v", check)
	}
}

// On an empty board every move across has a twin down with the same
// score, so the best move is tied
func TestCheckRiddleTied(t *testing.T) {
	riddle := Riddle{Board: make([]string, BoardSize), Rack: "aðeinsp"}
	for i := range riddle.Board {
		riddle.Board[i] = "..............."
	}
	_, best, score := movesFor(t, MovesRequest{
		Locale: "is_IS", BoardType: "standard", Board: riddle.Board, Rack: riddle.Rack, Limit: 1,
	})
	riddle.Solution = Solution{Description: best, Score: score}
	check := checkRiddle(t, riddle)
	if check.Verdict != RiddleTied || check.SolutionScore != score ||
		check.BestScore != score || check.Best == best {
		t.Errorf("Expected %v for %v to be tied with another move, got %+v", best, score, check)
	}
}

func TestCheckRiddleInvalid(t *testing.T) {
	cases := map[string]func(*Riddle){
		"too few rows":    func(r *Riddle) { r.Board = r.Board[1:] },
		"short row":       func(r *Riddle) { r.Board[0] = "......" },
		"foreign letter":  func(r *Riddle) { r.Board[14] = "c.............." },
		"empty rack":      func(r *Riddle) { r.Rack = "" },
		"long rack":       func(r *Riddle) { r.Rack = "nyatreþa" },
		"foreign in rack": func(r *Riddle) { r.Rack = "nyatrec" },
		"no description":  func(r *Riddle) { r.Solution.Description = "" },
		"no word":         func(r *Riddle) { r.Solution.Description = "9G" },
	}
	for name, spoil := range cases {
		riddle := riddleThreytan()
		spoil(&riddle)
		if check, err := CheckRiddle(&riddle, "is_IS", "standard"); err == nil {
			t.Errorf("%v: expected an error, got %+v", name, check)
		}
	}
	riddle := riddleThreytan()
	if _, err := CheckRiddle(&riddle, "is_IS", "hexagonal"); err == nil {
		t.Errorf("Expected an error for an unknown board type")
	}
}

func TestRiddleRecordJSON(t *testing.T) {
	riddle := riddleThreytan()
	riddleJSON, err := json.Marshal(riddle)
	if err != nil {
		t.Fatalf("Cannot marshal a riddle: %v", err)
	}
	asText, err := json.Marshal(string(riddleJSON))
	if err != nil {
		t.Fatalf("Cannot marshal a string: %v", err)
	}
	// The riddle as an object, and as the text of one
	for _, content := range []string{string(riddleJSON), string(asText)} {
		input := `[{"date": "2026-12-20", "locale": "is_IS", "riddle": ` + content + `}]`
		var records []RiddleRecord
		if err := json.Unmarshal([]byte(input), &records); err != nil {
			t.Fatalf("Cannot parse %v: %v", input, err)
		}
		if len(records) != 1 || records[0].Date != "2026-12-20" || records[0].Locale != "is_IS" {
			t.Fatalf("Unexpected records: %+v", records)
		}
		got := records[0].Riddle
		if got.Rack != riddle.Rack || len(got.Board) != BoardSize ||
			got.Solution.Description != "9G þreytan" || got.Solution.Score != 98 {
			t.Errorf("Unexpected riddle: %+v", got)
		}
	}
	for _, input := range []string{
		`[{"date": "2026-12-20", "locale": "is_IS"}]`,
		`[{"date": "2026-12-20", "locale": "is_IS", "riddle": "not json"}]`,
		`[{"date": "2026-12-20", "locale": "is_IS", "riddle": 5}]`,
	} {
		var records []RiddleRecord
		if err := json.Unmarshal([]byte(input), &records); err == nil {
			t.Errorf("Expected an error for %v, got %+v", input, records)
		}
	}
}
