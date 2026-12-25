package main

import (
	"context"
	"flag"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/joho/godotenv"
	skrafl "github.com/vthorsteinsson/GoSkrafl"
	"github.com/vthorsteinsson/GoSkrafl/riddlepg"
)

// The stores that the riddles can be written to
const (
	// The riddles table of a Netskrafl backend's PostgreSQL database,
	// which is where the backends read their riddles
	storePostgres = "postgres"
	// Google Cloud Datastore, where the backends kept their riddles
	// until they moved to PostgreSQL
	storeDatastore = "datastore"
)

func main() {
	// Load .env files in order of precedence (later files override earlier ones)
	_ = godotenv.Load(".env")       // Load defaults (safe to commit)
	_ = godotenv.Load(".env.local") // Load local overrides (never commit)

	// Parse flags
	startDate := flag.String("start-date", "", "Start date (YYYY-MM-DD)")
	endDate := flag.String("end-date", "", "End date (YYYY-MM-DD)")
	locale := flag.String("locale", "is_IS", "Locale(s) for riddle generation (comma-separated)")
	store := flag.String("store", storePostgres,
		"Where the riddles are stored: postgres (the riddles table of a Netskrafl backend) or datastore")
	databaseURL := flag.String("database-url", os.Getenv("DATABASE_URL"),
		"PostgreSQL connection URL, for -store postgres (default: the DATABASE_URL environment variable)")
	overwrite := flag.Bool("overwrite", false,
		"Replace the riddles that exist for dates still to come (those of today and earlier are never replaced)")
	projectID := flag.String("project-id", os.Getenv("PROJECT_ID"), "Google Cloud project ID, for -store datastore")
	namespace := flag.String("namespace", "", "Datastore namespace, for -store datastore")
	workers := flag.Int("workers", 0, "Number of workers (0 = NumCPU)")
	timeLimit := flag.Int("time-limit", 20, "Time limit in seconds per riddle")
	candidates := flag.Int("candidates", 100, "Number of candidates to generate per riddle")
	minScore := flag.Int("min-score", 40, "Minimum acceptable best move score")
	dryRun := flag.Bool("dry-run", false, "Test mode without database writes")

	flag.Parse()

	// Validate required flags
	if *startDate == "" || *endDate == "" {
		log.Fatal("Both -start-date and -end-date are required")
	}
	// A dry run stores nothing, so it needs no store
	if !*dryRun {
		switch *store {
		case storePostgres:
			if *databaseURL == "" {
				log.Fatal("A database URL is required (set the DATABASE_URL env var or use the -database-url flag)")
			}
		case storeDatastore:
			if *projectID == "" {
				log.Fatal("Project ID is required (set PROJECT_ID env var or use -project-id flag)")
			}
		default:
			log.Fatalf("Unknown store '%v': use %v or %v", *store, storePostgres, storeDatastore)
		}
	}

	// Parse dates
	start, err := time.Parse("2006-01-02", *startDate)
	if err != nil {
		log.Fatalf("Invalid start date: %v", err)
	}
	end, err := time.Parse("2006-01-02", *endDate)
	if err != nil {
		log.Fatalf("Invalid end date: %v", err)
	}
	if end.Before(start) {
		log.Fatalf("End date must be after start date")
	}

	// Parse locales
	locales := strings.Split(*locale, ",")
	for i, loc := range locales {
		locales[i] = strings.TrimSpace(loc)
	}

	// Determine number of workers
	numWorkers := *workers
	if numWorkers <= 0 {
		numWorkers = runtime.NumCPU()
	}

	// Create riddle generator config
	config := skrafl.RiddleGeneratorConfig{
		Overwrite:     *overwrite,
		ProjectID:     *projectID,
		Namespace:     *namespace,
		Workers:       numWorkers,
		TimeLimit:     time.Duration(*timeLimit) * time.Second,
		NumCandidates: *candidates,
		MinScore:      *minScore,
		DryRun:        *dryRun,
	}

	// Create and run the generator
	var generator *skrafl.RiddleGenerator
	if *dryRun || *store == storeDatastore {
		generator, err = skrafl.NewRiddleGenerator(config)
		if err != nil {
			log.Fatalf("Failed to create riddle generator: %v", err)
		}
	} else {
		pgStore, err := riddlepg.New(context.Background(), *databaseURL)
		if err != nil {
			log.Fatalf("Cannot store riddles in PostgreSQL: %v", err)
		}
		generator = skrafl.NewRiddleGeneratorWithStore(config, pgStore)
	}
	defer generator.Close()

	if err := generator.GenerateForDateRange(start, end, locales); err != nil {
		log.Fatalf("Failed to generate riddles: %v", err)
	}
}
