package api

import (
	"context"
	"database/sql"
	"factorbacktest/internal/logger"
	"factorbacktest/internal/repository"
	"factorbacktest/internal/util"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestSkipAPIRequestAudit(t *testing.T) {
	tests := []struct {
		method string
		path   string
		skip   bool
	}{
		{http.MethodGet, "/", true},
		{http.MethodGet, "/publishedStrategies", false},
		{http.MethodPost, "/", false},
		{http.MethodGet, "/usageStats", false},
		{http.MethodGet, "//", false},
	}

	for _, tc := range tests {
		got := skipAPIRequestAudit(tc.method, tc.path)
		if got != tc.skip {
			t.Errorf("skipAPIRequestAudit(%q, %q) = %v, want %v", tc.method, tc.path, got, tc.skip)
		}
	}
}

func TestRequestAuditWithOneConnection(t *testing.T) {
	for _, phase := range []string{"insert", "update", "neither"} {
		t.Run("pool_held_during_"+phase, func(t *testing.T) {
			db, err := util.NewTestDb()
			require.NoError(t, err)
			db.SetMaxOpenConns(1)
			require.NoError(t, db.Ping())
			route := "/audit-test/" + uuid.NewString()
			t.Cleanup(func() {
				defer db.Close()
				_, err := db.Exec(`DELETE FROM api_request WHERE route = $1`, route)
				require.NoError(t, err)
			})

			r := gin.New()
			h := ApiHandler{Db: db, ApiRequestRepository: repository.ApiRequestRepositoryHandler{}}
			r.Use(func(c *gin.Context) {
				c.Set(logger.ContextKey, zap.NewNop().Sugar())
			}, h.logRequestMiddlware)
			requestCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var requestID string
			var held *sql.Tx
			var holdErr error
			holdPool := func() {
				// Release the connection even if the audit write waits indefinitely.
				ctx, release := context.WithTimeout(context.Background(), 3*time.Second)
				t.Cleanup(release)
				held, holdErr = db.BeginTx(ctx, nil)
			}
			r.GET(route, func(c *gin.Context) {
				requestID = c.GetString("requestID")
				if phase == "update" {
					holdPool()
				}
				c.String(http.StatusAccepted, "handled")
				if phase == "neither" {
					cancel()
				}
			})
			if phase == "insert" {
				holdPool()
				require.NoError(t, holdErr)
			}

			response := httptest.NewRecorder()
			r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, route, nil).WithContext(requestCtx))
			if held != nil {
				require.NoError(t, held.Rollback(), "audit %s waited for the pool to free a connection", phase)
			}
			require.NoError(t, holdErr)
			require.Equal(t, http.StatusAccepted, response.Code)
			require.Equal(t, "handled", response.Body.String())

			if phase == "insert" {
				require.Empty(t, requestID)
				var count int
				require.NoError(t, db.QueryRow(`SELECT count(*) FROM api_request WHERE route = $1`, route).Scan(&count))
				require.Zero(t, count)
			} else {
				require.NotEmpty(t, requestID)
				var status sql.NullInt32
				var body sql.NullString
				require.NoError(t, db.QueryRow(`SELECT status_code, response_body FROM api_request WHERE request_id = $1 AND route = $2`, requestID, route).Scan(&status, &body))
				if phase == "update" {
					require.False(t, status.Valid)
				} else {
					require.Equal(t, sql.NullInt32{Int32: http.StatusAccepted, Valid: true}, status)
					require.Equal(t, sql.NullString{String: "handled", Valid: true}, body)
				}
			}
		})
	}
}
