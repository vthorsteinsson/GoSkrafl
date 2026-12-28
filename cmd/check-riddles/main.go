// Command check-riddles checks stored riddles against the current
// dictionary and move generator. Run it after a vocabulary change, on the
// riddles that are still to come: a word that has been added can beat a
// riddle's stored solution, and the solution's own word can have been
// removed.
//
// The riddles are read as JSON from a file, or from standard input when
// the file is given as "-": an array of objects with the keys "date",
// "locale" and "riddle", where "riddle" is the stored riddle, as an
// object or as the JSON text of one. For example, from PostgreSQL:
//
//	psql "$DATABASE_URL" -At -c "select json_agg(json_build_object(
//	  'date', date, 'locale', locale, 'riddle', riddle_json))
//	  from riddles" | go run ./cmd/check-riddles -
//
// The exit status is 0 if every riddle checked is sound, 1 if any is
// not, and 2 if the riddles could not be read.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	skrafl "github.com/vthorsteinsson/GoSkrafl"
)

func main() {
	today := time.Now().UTC().Format("2006-01-02")
	from := flag.String("from", today, "Check the riddles from this date on (YYYY-MM-DD)")
	to := flag.String("to", "", "Check the riddles up to and including this date (YYYY-MM-DD)")
	all := flag.Bool("all", false, "Check every riddle in the input, whatever its date")
	boardType := flag.String("board-type", "standard", "Board type of the riddles")
	verbose := flag.Bool("v", false, "List every riddle, not only those that fail")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(),
			"Usage: check-riddles [flags] <file with riddles as JSON, or - for standard input>\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	var data []byte
	var err error
	if flag.Arg(0) == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(flag.Arg(0))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot read the riddles: %v\n", err)
		os.Exit(2)
	}
	var records []skrafl.RiddleRecord
	if err := json.Unmarshal(data, &records); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot parse the riddles: %v\n", err)
		os.Exit(2)
	}
	sort.SliceStable(records, func(i, j int) bool {
		if records[i].Date != records[j].Date {
			return records[i].Date < records[j].Date
		}
		return records[i].Locale < records[j].Locale
	})

	checked, failed := 0, 0
	for i := range records {
		rec := &records[i]
		// Dates in the form YYYY-MM-DD compare as strings
		if !*all && (rec.Date < *from || (*to != "" && rec.Date > *to)) {
			continue
		}
		checked++
		solution := rec.Riddle.Solution
		stored := fmt.Sprintf("%v for %v", solution.Description, solution.Score)
		check, err := skrafl.CheckRiddle(&rec.Riddle, rec.Locale, *boardType)
		if err != nil {
			failed++
			fmt.Printf("%v %v  ERROR  %v\n", rec.Date, rec.Locale, err)
			continue
		}
		var detail string
		switch check.Verdict {
		case skrafl.RiddleOK:
			if *verbose {
				fmt.Printf("%v %v  ok  %v\n", rec.Date, rec.Locale, stored)
			}
			continue
		case skrafl.RiddleBeaten:
			detail = fmt.Sprintf("the solution %v is beaten by %v for %v",
				stored, check.Best, check.BestScore)
		case skrafl.RiddleTied:
			detail = fmt.Sprintf("the solution %v is tied with %v", stored, check.Best)
		case skrafl.RiddleScoreChanged:
			detail = fmt.Sprintf("the solution %v now scores %v", stored, check.SolutionScore)
		case skrafl.RiddleUnplayable:
			detail = fmt.Sprintf("the solution %v is not a valid move", stored)
			if check.Best != "" {
				detail += fmt.Sprintf("; the best move is %v for %v", check.Best, check.BestScore)
			}
		}
		failed++
		fmt.Printf("%v %v  FAILED  %v\n", rec.Date, rec.Locale, detail)
	}

	fmt.Printf("%v riddles checked, %v failed\n", checked, failed)
	if failed > 0 {
		os.Exit(1)
	}
}
