package integration_tests

import (
	"context"
	"testing"
	"time"

	"factorbacktest/internal/db/models/postgres/public/model"
	"factorbacktest/internal/repository"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestLatestTradingDayReleasesConnection(t *testing.T) {
	manager, err := NewTestDbManager()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, manager.Close()) })

	db := manager.DB()
	db.SetMaxOpenConns(1)
	repo := repository.NewAdjustedPriceRepository(db)

	missingDay, err := repo.LatestTradingDay()
	require.Error(t, err)
	require.Nil(t, missingDay)

	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	prices := make([]model.AdjustedPrice, 0, 5)
	for _, symbol := range []string{"AAA", "BBB", "CCC", "DDD"} {
		prices = append(prices, model.AdjustedPrice{Symbol: symbol, Date: day, Price: decimal.NewFromInt(100), CreatedAt: day})
	}
	prices = append(prices, model.AdjustedPrice{Symbol: "AAA", Date: day.AddDate(0, 0, 1), Price: decimal.NewFromInt(100), CreatedAt: day})
	require.NoError(t, repo.Add(nil, prices))

	days, err := repo.ListTradingDays(day, day.AddDate(0, 0, 1))
	require.NoError(t, err)
	require.Len(t, days, 1)
	require.True(t, day.Equal(days[0]))

	for range 3 {
		got, err := repo.LatestTradingDay()
		require.NoError(t, err)
		require.NotNil(t, got)
		require.True(t, day.Equal(*got), "latest trading day = %v, want %v", got, day)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		err = db.PingContext(ctx)
		cancel()
		require.NoError(t, err, "the next query must be able to acquire the only connection")
	}
}
