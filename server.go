// server.go
//
// Copyright (C) 2024 Vilhjálmur Þorsteinsson / Miðeind ehf.
//
// This file implements a compact HTTP server that receives
// JSON encoded requests and returns JSON encoded responses.

package skrafl

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"sort"
	"time"
	"unicode"
)

// A class describing incoming /moves requests
type MovesRequest struct {
	Locale    string   `json:"locale"`
	BoardType string   `json:"board_type"`
	Board     []string `json:"board"`
	Rack      string   `json:"rack"`
	Limit     int      `json:"limit"`
	// The tile set of the game, by name (see tileSetByName). Optional:
	// if empty, the default tile set for the locale and board type is used.
	TileSet string `json:"tile_set"`
}

// A class describing incoming /riddle requests
type RiddleRequest struct {
	Locale           string `json:"locale"`
	BoardType        string `json:"boardType"`
	TimeLimitSeconds int    `json:"timeLimitSeconds"`
}

// A kludge to be able to marshal a Move with its score
type MoveWithScore struct {
	json.Marshaler
	Move  Move
	Score int
}

func (m *MoveWithScore) MarshalJSON() ([]byte, error) {
	// Let the move marshal itself, but adding the score
	return m.Move.Marshal(m.Score)
}

// The JSON response header
type HeaderJson struct {
	Version string          `json:"version"`
	Count   int             `json:"count"`
	Moves   []MoveWithScore `json:"moves"`
}

// Map a requested locale string to a dictionary and tile set
func decodeLocale(locale string, boardType string) (*Dawg, *TileSet, error) {
	// Obtain the first three characters of locale
	locale3 := locale
	if len(locale) > 3 {
		locale3 = locale[0:3]
	}
	var dictionary string
	if locale == "" || locale == "en_US" || locale == "en-US" {
		// U.S. English
		dictionary = "otcwl"
	} else if locale == "en" || locale3 == "en_" || locale3 == "en-" {
		// U.K. English (SOWPODS)
		dictionary = "sowpods"
	} else if locale == "is" || locale3 == "is_" || locale3 == "is-" {
		// Icelandic
		dictionary = "ice"
	} else if locale == "pl" || locale3 == "pl_" || locale3 == "pl-" {
		// Polish
		dictionary = "osps"
	} else if locale == "nb" || locale3 == "nb_" || locale3 == "nb-" {
		// Norwegian (Bokmål)
		dictionary = "nsf"
	} else if locale == "nn" || locale3 == "nn_" || locale3 == "nn-" {
		// Norwegian (Nynorsk)
		dictionary = "nynorsk"
	} else if locale == "no" || locale3 == "no_" || locale3 == "no-" {
		// Generic Norwegian - we assume Bokmål
		dictionary = "nsf"
	} else {
		// Default to U.S. English for other locales
		dictionary = "otcwl"
	}

	var tileSet *TileSet
	var dawg *Dawg

	switch dictionary {
	case "otcwl":
		dawg = OtcwlDictionary
		if boardType == "explo" {
			tileSet = NewEnglishTileSet
		} else {
			tileSet = EnglishTileSet
		}
	case "sowpods":
		dawg = SowpodsDictionary
		if boardType == "explo" {
			tileSet = NewEnglishTileSet
		} else {
			tileSet = EnglishTileSet
		}
	case "ice":
		dawg = IcelandicDictionary
		tileSet = NewIcelandicTileSet
	case "osps":
		dawg = OspsDictionary
		tileSet = PolishTileSet
	case "nsf":
		dawg = NorwegianBokmålDictionary
		tileSet = NorwegianTileSet
	case "nynorsk":
		dawg = NorwegianNynorskDictionary
		tileSet = NorwegianTileSet
	default:
		// Should not happen
		return nil, nil, fmt.Errorf("unknown dictionary: %v", dictionary)
	}

	return dawg, tileSet, nil
}

// boardFromRows creates a board of the given type and places on it the
// tiles described by rows: one string per row and one letter per square,
// with '.' or ' ' for an empty square and an uppercase letter for a blank
// tile that has been given that letter. The error texts are worded for
// the clients of the /moves endpoint.
func boardFromRows(boardType string, rows []string, tileSet *TileSet) (*Board, error) {
	if len(rows) != BoardSize {
		return nil, fmt.Errorf("Invalid board. Must be %v rows.", BoardSize)
	}
	board, err := NewBoard(boardType)
	if err != nil {
		return nil, fmt.Errorf("Unsupported board type: %v", boardType)
	}
	for r, rowString := range rows {
		row := []rune(rowString)
		if len(row) != BoardSize {
			return nil, fmt.Errorf(
				"Invalid board row (#%v). Must be %v characters long.",
				r,
				BoardSize,
			)
		}
		for c, letter := range row {
			if letter != '.' && letter != ' ' {
				meaning := letter
				score := 0
				// Uppercase letters represent
				// blank tiles that have been assigned a letter;
				// convert these to lowercase letters and
				// give them a score of 0
				if unicode.IsUpper(letter) {
					meaning = unicode.ToLower(letter)
					letter = '?'
				} else {
					score = tileSet.Scores[letter]
				}
				if !tileSet.Contains(letter) {
					return nil, fmt.Errorf("Invalid letter '%c' at %v,%v.", letter, r, c)
				}
				t := &Tile{
					Letter:  letter,
					Meaning: meaning,
					Score:   score,
				}
				if ok := board.PlaceTile(r, c, t); !ok {
					// Should not happen, and if it does, it's a serious bug,
					// so no point in continuing
					panic(fmt.Sprintf("Square already occupied: %v,%v", r, c))
				}
			}
		}
	}
	return board, nil
}

// Handle an incoming /moves request
func HandleMovesRequest(w http.ResponseWriter, req MovesRequest) {
	// Set the board type, dictionary and tile set
	boardType := req.BoardType
	if boardType != "standard" && boardType != "explo" {
		msg := "Invalid board type. Must be 'standard' or 'explo'.\n"
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Map the request's locale to a dawg and a tile set
	locale := req.Locale
	dawg, tileSet, err := decodeLocale(locale, boardType)
	if err != nil {
		http.Error(w, fmt.Sprintf("Invalid locale '%s'", locale), http.StatusBadRequest)
		return
	}
	if req.TileSet != "" {
		// The client names the game's tile set explicitly: it must exist
		// and belong to the language of the locale's dictionary
		named, ok := tileSetByName(req.TileSet)
		if !ok {
			http.Error(w, fmt.Sprintf("Unknown tile set '%s'", req.TileSet), http.StatusBadRequest)
			return
		}
		if !named.allows(dawg) {
			msg := fmt.Sprintf("Tile set '%s' cannot be used with locale '%s'", req.TileSet, locale)
			http.Error(w, msg, http.StatusBadRequest)
			return
		}
		tileSet = named.tileSet
	}

	rackRunes := []rune(req.Rack)
	if len(rackRunes) == 0 || len(rackRunes) > RackSize {
		msg := "Invalid rack.\n"
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	board, err := boardFromRows(boardType, req.Board, tileSet)
	if err != nil {
		http.Error(w, err.Error()+"\n", http.StatusBadRequest)
		return
	}

	// The board must either be empty or have a tile in the start square
	if board.NumTiles > 0 && !board.HasStartTile() {
		msg := "The start square must be occupied.\n"
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Parse the incoming rack string
	rack := NewRack(rackRunes, tileSet)
	if rack == nil {
		msg := "Rack contains invalid letter.\n"
		http.Error(w, msg, http.StatusBadRequest)
		return
	}

	// Create a fresh GameState object, then find the valid moves
	exchangeForbidden := tileSet.Size-board.NumTiles-2*RackSize < RackSize
	state := NewState(
		dawg,
		tileSet,
		board,
		rack,
		exchangeForbidden,
	)

	// Generate all valid moves and calculate their scores
	moves := state.GenerateMoves()
	movesWithScores := make([]MoveWithScore, len(moves))
	for i, move := range moves {
		movesWithScores[i] = MoveWithScore{
			Move:  move,
			Score: move.Score(state),
		}
	}
	// Sort the movesWithScores list in descending order by Score
	sort.Slice(movesWithScores, func(i, j int) bool {
		return movesWithScores[i].Score > movesWithScores[j].Score
	})
	// If a limit is specified, use that as a cap on the number of moves returned
	if req.Limit > 0 {
		movesWithScores = movesWithScores[0:min(req.Limit, len(movesWithScores))]
	}

	// Return the result as JSON, written to the http.ResponseWriter w
	result := HeaderJson{
		Version: "1.0",
		Count:   len(movesWithScores),
		Moves:   movesWithScores,
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		// Unable to generate valid JSON
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// Handle an incoming /riddle request
func HandleGenerateRiddle(w http.ResponseWriter, req RiddleRequest) {
	if req.Locale == "" {
		http.Error(w, "Locale must be specified", http.StatusBadRequest)
		return
	}

	boardType := req.BoardType
	if boardType == "" {
		boardType = "standard"
	} else if boardType != "standard" && boardType != "explo" {
		http.Error(w, "Invalid board type. Must be 'standard' or 'explo'", http.StatusBadRequest)
		return
	}

	// Use timeLimitSeconds from request, default to 15 seconds if not specified
	timeLimitSeconds := req.TimeLimitSeconds
	if timeLimitSeconds <= 0 {
		timeLimitSeconds = 15
	}
	timeLimit := time.Duration(timeLimitSeconds) * time.Second
	numWorkers := runtime.NumCPU() // Use the available CPU cores by default

	dawg, tileSet, err := decodeLocale(req.Locale, boardType)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	params := GenerationParams{
		Locale:        req.Locale,
		BoardType:     boardType,
		Dawg:          dawg,
		TileSet:       tileSet,
		TimeLimit:     timeLimit,
		NumWorkers:    numWorkers,
		NumCandidates: 50, // Try to generate up to 50 candidates
	}

	// Select the appropriate riddle selection heuristics for the locale
	heuristics := DefaultHeuristics
	if params.Locale == "is" || params.Locale == "is_IS" {
		heuristics = IcelandicHeuristics
	}

	riddle, stats, err := GenerateRiddle(params, heuristics)
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	if err := json.NewEncoder(w).Encode(riddle); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
	// Log statistics about the riddle generation
	log.Printf("Riddle generated for locale '%s': %+v", req.Locale, stats)
}

// Prepare an error/false response
var OK_FALSE_RESPONSE = map[string]bool{"ok": false}

type WordCheckRequest struct {
	Locale string   `json:"locale"`
	Word   string   `json:"word"`
	Words  []string `json:"words"`
}

type WordCheckResultPair [2]any

// Handle a /wordcheck request
func HandleWordCheckRequest(w http.ResponseWriter, req WordCheckRequest) {
	words := req.Words

	// Sanity check the word list: we should never need to
	// check more than 16 words (major-axis word plus
	// up to 15 cross-axis words)
	if len(words) == 0 || len(words) > BoardSize+1 {
		json.NewEncoder(w).Encode(OK_FALSE_RESPONSE)
		return
	}

	// Obtain the correct DAWG for the given locale
	dawg, _, err := decodeLocale(req.Locale, "explo")
	if err != nil {
		// Return false response for invalid locale in word check
		json.NewEncoder(w).Encode(OK_FALSE_RESPONSE)
		return
	}

	// Check the words against the dictionary
	allValid := true
	valid := make([]WordCheckResultPair, len(words))
	for i, word := range words {
		wordLen := len([]rune(word))
		if wordLen == 0 || wordLen > BoardSize {
			// This word is empty or too long, something is wrong
			json.NewEncoder(w).Encode(OK_FALSE_RESPONSE)
			return
		}
		found := dawg.Find(word)
		valid[i] = WordCheckResultPair{word, found}
		if !found {
			allValid = false
		}
	}

	result := map[string]any{
		"word":  req.Word, // Presently not used
		"ok":    allValid,
		"valid": valid,
	}
	json.NewEncoder(w).Encode(result)
}
