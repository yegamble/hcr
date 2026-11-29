// Command hcr runs the API server and its operator tasks.
//
//	hcr serve
//	hcr import-buildings -file buildings.csv -year 2025 -retrieved 2026-10-15
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/yegamble/hcr/api/internal/db"
	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/hcrimport"
	"github.com/yegamble/hcr/api/internal/httpapi"
	"github.com/yegamble/hcr/api/internal/publication"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: hcr <serve|import-buildings> [flags]")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://hcr:hcr@localhost:5433/hcr?sslmode=disable"))
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	switch os.Args[1] {
	case "serve":
		err = serve(ctx, pool)
	case "import-buildings":
		err = importBuildings(ctx, pool, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context, pool *pgxpool.Pool) error {
	window := publication.DefaultConfirmationWindow
	if v := os.Getenv("CONFIRMATION_WINDOW"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return fmt.Errorf("CONFIRMATION_WINDOW must be a positive duration such as 48h")
		}
		window = d
	}
	q := dbgen.New(pool)
	if err := bootstrapAdmin(ctx, q); err != nil {
		return err
	}
	s := &httpapi.Server{
		Pool: pool, Q: q, Now: time.Now, ConfirmationWindow: window,
		EvidenceDir: env("EVIDENCE_DIR", "./data/evidence"),
	}
	addr := env("LISTEN_ADDR", "127.0.0.1:8080")
	log.Printf("listening on %s (confirmation window %s)", addr, window)
	return s.Routes().Start(addr)
}

// bootstrapAdmin creates or re-keys the reviewer account named by
// ADMIN_EMAIL / ADMIN_PASSWORD. Without both, no admin is created.
func bootstrapAdmin(ctx context.Context, q *dbgen.Queries) error {
	email, password := strings.ToLower(os.Getenv("ADMIN_EMAIL")), os.Getenv("ADMIN_PASSWORD")
	if email == "" || password == "" {
		return nil
	}
	if len(password) < 10 || len(password) > 72 {
		return fmt.Errorf("ADMIN_PASSWORD must be 10 to 72 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return q.UpsertAdmin(ctx, dbgen.UpsertAdminParams{Email: email, PasswordHash: string(hash)})
}

func importBuildings(ctx context.Context, pool *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("import-buildings", flag.ExitOnError)
	file := fs.String("file", "", "CSV with borough,address[,zip,bbl,bin] columns")
	source := fs.String("source", "HCR/RGB building list", "publisher of the file")
	year := fs.Int("year", 0, "registration year the file covers")
	retrieved := fs.String("retrieved", "", "date the file was retrieved from the publisher (YYYY-MM-DD)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || *year == 0 || *retrieved == "" {
		return fmt.Errorf("-file, -year and -retrieved are required")
	}
	retrievedAt, err := time.Parse("2006-01-02", *retrieved)
	if err != nil {
		return fmt.Errorf("-retrieved: %w", err)
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	res, err := hcrimport.Import(ctx, pool, data, hcrimport.Options{
		Source: *source, RegistrationYear: *year, FileName: filepath.Base(*file), RetrievedAt: retrievedAt,
	})
	if err != nil {
		return err
	}
	for _, s := range res.Skipped {
		log.Printf("skipped %s", s)
	}
	log.Printf("rows seen: %d, buildings created: %d, skipped: %d", res.RowsSeen, res.RowsCreated, len(res.Skipped))
	return nil
}
