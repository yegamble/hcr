// Package hcrimport loads a building directory CSV into the internal
// building table. The directory only identifies candidate buildings: it says
// nothing about any individual apartment's stabilization or vacancy, and an
// import never touches listings or their confirmation times.
package hcrimport

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/listingrules"
)

// Options describes where the file came from.
type Options struct {
	Source           string
	RegistrationYear int
	FileName         string
	RetrievedAt      time.Time
}

// Result summarizes one import run.
type Result struct {
	RowsSeen    int
	RowsCreated int
	Skipped     []string
}

// Import reads a CSV with a header row containing at least "borough" and
// "address" (optional: zip, bbl, bin). Re-running the same file is a no-op
// for existing buildings.
func Import(ctx context.Context, pool *pgxpool.Pool, data []byte, opts Options) (Result, error) {
	var res Result
	r := csv.NewReader(strings.NewReader(string(data)))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return res, fmt.Errorf("read header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := col["borough"]; !ok {
		return res, errors.New(`missing "borough" column`)
	}
	if _, ok := col["address"]; !ok {
		return res, errors.New(`missing "address" column`)
	}
	field := func(rec []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	sum := sha256.Sum256(data)

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		importID, err := q.CreateSourceImport(ctx, dbgen.CreateSourceImportParams{
			Source: opts.Source, RegistrationYear: int32(opts.RegistrationYear), FileName: opts.FileName,
			FileSha256: hex.EncodeToString(sum[:]), RetrievedAt: opts.RetrievedAt,
		})
		if err != nil {
			return err
		}
		for line := 2; ; line++ {
			rec, err := r.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("line %d: %w", line, err)
			}
			res.RowsSeen++
			raw := field(rec, "address")
			borough, ok := listingrules.NormalizeBorough(field(rec, "borough"))
			normalized := listingrules.NormalizeAddress(raw)
			if !ok || normalized == "" {
				res.Skipped = append(res.Skipped, fmt.Sprintf("line %d: unrecognized borough or empty address", line))
				continue
			}
			zip, bbl, bin := field(rec, "zip"), field(rec, "bbl"), field(rec, "bin")
			id, err := q.FindBuildingByAddress(ctx, dbgen.FindBuildingByAddressParams{Borough: borough, NormalizedAddress: normalized})
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				id, err = q.CreateBuilding(ctx, dbgen.CreateBuildingParams{
					Borough: borough, DisplayAddress: raw, Zip: zip, Bbl: bbl, Bin: bin, HcrListed: true, LastImportID: &importID,
				})
				if err != nil {
					return err
				}
				if err := q.CreateBuildingAddress(ctx, dbgen.CreateBuildingAddressParams{
					BuildingID: id, Borough: borough, NormalizedAddress: normalized, RawAddress: raw,
				}); err != nil {
					return err
				}
				res.RowsCreated++
			case err != nil:
				return err
			default:
				if err := q.TouchBuildingFromImport(ctx, dbgen.TouchBuildingFromImportParams{
					ID: id, LastImportID: &importID, Zip: zip, Bbl: bbl, Bin: bin,
				}); err != nil {
					return err
				}
			}
		}
		return q.FinishSourceImport(ctx, dbgen.FinishSourceImportParams{
			ID: importID, RowsSeen: int32(res.RowsSeen), RowsCreated: int32(res.RowsCreated),
		})
	})
	return res, err
}
