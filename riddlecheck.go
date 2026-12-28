// riddlecheck.go
//
// Copyright (C) 2026 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// This file implements the checking of stored riddles against the
// current dictionary and move generator.

package skrafl

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RiddleVerdict is the outcome of checking a stored riddle
type RiddleVerdict int

const (
	// RiddleOK means that the stored solution is the best move,
	// with the stored score
	RiddleOK RiddleVerdict = iota
	// RiddleBeaten means that another move scores more than the
	// stored solution, or that the solution itself scores more with
	// its blank tiles on other squares
	RiddleBeaten
	// RiddleTied means that another move scores as much as the
	// stored solution
	RiddleTied
	// RiddleScoreChanged means that the stored solution is the best
	// move, but that its score is not the stored one
	RiddleScoreChanged
	// RiddleUnplayable means that the stored solution is not a valid move
	RiddleUnplayable
)

func (v RiddleVerdict) String() string {
	switch v {
	case RiddleOK:
		return "ok"
	case RiddleBeaten:
		return "beaten"
	case RiddleTied:
		return "tied"
	case RiddleScoreChanged:
		return "score changed"
	case RiddleUnplayable:
		return "unplayable"
	}
	return fmt.Sprintf("RiddleVerdict(%d)", int(v))
}

// RiddleCheck is the result of checking a stored riddle
type RiddleCheck struct {
	Verdict RiddleVerdict
	// SolutionScore is the score of the stored solution now,
	// or 0 if it is not a valid move
	SolutionScore int
	// Best is the move that the verdict rests on, in the form of
	// Solution.Description, and BestScore is its score: the move that
	// beats or ties the stored solution, and otherwise the best move
	Best      string
	BestScore int
	// NumMoves is the number of valid tile moves
	NumMoves int
}

// CheckRiddle generates the moves of a stored riddle with the current
// dictionary and move generator, and compares them with the solution
// that was stored when the riddle was generated. A riddle goes stale
// when the vocabulary changes: a word that has been added can beat the
// solution, and the solution's own word can have been removed.
//
// Moves that lay the same letters on the same squares and differ only
// in which of the tiles are blanks are the same play to a player. Such
// moves do not tie with one another; the play counts with the best
// score among them.
func CheckRiddle(riddle *Riddle, locale string, boardType string) (*RiddleCheck, error) {
	dawg, tileSet, err := decodeLocale(locale, boardType)
	if err != nil {
		return nil, err
	}
	board, err := boardFromRows(boardType, riddle.Board, tileSet)
	if err != nil {
		return nil, err
	}
	rackRunes := []rune(riddle.Rack)
	if len(rackRunes) == 0 || len(rackRunes) > RackSize {
		return nil, fmt.Errorf("invalid rack '%v'", riddle.Rack)
	}
	rack := NewRack(rackRunes, tileSet)
	if rack == nil {
		return nil, fmt.Errorf("rack '%v' contains an invalid letter", riddle.Rack)
	}
	// The description of the solution, "<coordinate> <word>", is what
	// the generator wrote from the move itself
	stored := riddle.Solution.Description
	coord, word, ok := strings.Cut(stored, " ")
	if !ok || coord == "" || word == "" {
		return nil, fmt.Errorf("invalid solution description '%v'", stored)
	}
	play := coord + " " + strings.ReplaceAll(word, "?", "")

	exchangeForbidden := tileSet.Size-board.NumTiles-2*RackSize < RackSize
	state := NewState(dawg, tileSet, board, rack, exchangeForbidden)

	check := &RiddleCheck{}
	// The score of the stored solution as it stands, of the best move
	// that is the same play, and of the best move that is another play
	exactScore, playScore, otherScore := -1, -1, -1
	var playBest, otherBest string
	// better makes the choice between equal scores independent
	// of the order in which the moves are generated
	better := func(score int, desc string, bestScore int, best string) bool {
		return score > bestScore || (score == bestScore && desc < best)
	}
	for _, move := range state.GenerateMoves() {
		tm, ok := move.(*TileMove)
		if !ok {
			continue
		}
		check.NumMoves++
		score := tm.Score(state)
		desc := tm.String()
		if tm.Coordinate()+" "+tm.CleanWord() == play {
			if desc == stored {
				exactScore = score
			}
			if better(score, desc, playScore, playBest) {
				playScore, playBest = score, desc
			}
		} else if better(score, desc, otherScore, otherBest) {
			otherScore, otherBest = score, desc
		}
	}

	if playScore < 0 {
		// The solution's word is no longer valid at its place
		check.Verdict = RiddleUnplayable
		if otherScore >= 0 {
			check.Best, check.BestScore = otherBest, otherScore
		}
		return check, nil
	}
	if exactScore < 0 {
		// The same play is only generated with other blanks
		exactScore = playScore
	}
	check.SolutionScore = exactScore
	switch {
	case otherScore > playScore:
		check.Verdict = RiddleBeaten
		check.Best, check.BestScore = otherBest, otherScore
	case playScore > exactScore:
		check.Verdict = RiddleBeaten
		check.Best, check.BestScore = playBest, playScore
	case otherScore == playScore:
		check.Verdict = RiddleTied
		check.Best, check.BestScore = otherBest, otherScore
	case exactScore != riddle.Solution.Score:
		check.Verdict = RiddleScoreChanged
		check.Best, check.BestScore = stored, exactScore
	default:
		check.Verdict = RiddleOK
		check.Best, check.BestScore = stored, exactScore
	}
	return check, nil
}

// RiddleRecord is a stored riddle with its date and locale: the form
// in which riddles are exported from a database to be checked
type RiddleRecord struct {
	Date   string `json:"date"`
	Locale string `json:"locale"`
	Riddle Riddle `json:"riddle"`
}

// UnmarshalJSON accepts the riddle as a JSON object, or as a string
// that holds one, which is how the riddle is stored
func (r *RiddleRecord) UnmarshalJSON(data []byte) error {
	var raw struct {
		Date   string          `json:"date"`
		Locale string          `json:"locale"`
		Riddle json.RawMessage `json:"riddle"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	riddleJSON := []byte(raw.Riddle)
	if len(riddleJSON) > 0 && riddleJSON[0] == '"' {
		var text string
		if err := json.Unmarshal(riddleJSON, &text); err != nil {
			return err
		}
		riddleJSON = []byte(text)
	}
	if len(riddleJSON) == 0 {
		return fmt.Errorf("riddle of %v (%v) has no content", raw.Date, raw.Locale)
	}
	r.Date, r.Locale = raw.Date, raw.Locale
	r.Riddle = Riddle{}
	if err := json.Unmarshal(riddleJSON, &r.Riddle); err != nil {
		return fmt.Errorf("riddle of %v (%v): %w", raw.Date, raw.Locale, err)
	}
	return nil
}
