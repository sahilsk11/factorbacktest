package repository

import (
	"context"
	"factorbacktest/internal/domain"
	"factorbacktest/internal/util"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInterestRateBackfillUsesCallerTransaction(t *testing.T) {
	for _, commit := range []bool{false, true} {
		name := "rollback"
		if commit {
			name = "commit"
		}
		t.Run(name, func(t *testing.T) {
			db, err := util.NewTestDb()
			require.NoError(t, err)
			db.SetMaxOpenConns(1)
			first := time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC)
			second := first.AddDate(0, 1, 0)
			t.Cleanup(func() {
				defer db.Close()
				_, err := db.Exec(`DELETE FROM interest_rate WHERE date IN ($1, $2)`, first, second)
				require.NoError(t, err)
			})
			rates := domain.InterestRateMap{Rates: map[int]float64{12: 0.04, 24: 0.05}}
			r := interestRateRepository{fetchRates: func(time.Time) (domain.InterestRateMap, error) {
				return rates, nil
			}}

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			tx, err := db.BeginTx(ctx, nil)
			require.NoError(t, err)
			defer tx.Rollback()

			got, err := r.GetRatesOnDates([]time.Time{first, second}, tx)
			require.NoError(t, err)
			require.Equal(t, map[string]domain.InterestRateMap{
				first.Format(time.DateOnly): rates, second.Format(time.DateOnly): rates,
			}, got)
			countSQL := `SELECT count(*) FROM interest_rate WHERE date IN ($1, $2)`
			var count int
			require.NoError(t, tx.QueryRow(countSQL, first, second).Scan(&count), "backfill must finish before the caller's transaction times out")
			require.Equal(t, 4, count)

			var want int
			if commit {
				require.NoError(t, tx.Commit())
				want = 4
			} else {
				require.NoError(t, tx.Rollback())
			}
			require.NoError(t, db.QueryRow(countSQL, first, second).Scan(&count))
			require.Equal(t, want, count)
		})
	}
}
