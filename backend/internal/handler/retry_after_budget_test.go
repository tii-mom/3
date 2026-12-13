package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestHandleFailoverError_RetryAfterExceedsBudgetSkipsSameAccountRetry(t *testing.T) {
	mock := &mockTempUnscheduler{}
	fs := NewFailoverState(3, false)
	err := newTestFailoverErr(http.StatusTooManyRequests, true, false)
	err.RetryAfter = 30 * time.Second

	action := fs.HandleFailoverError(context.Background(), mock, 100, service.PlatformOpenAI, 3, err)

	require.Equal(t, FailoverContinue, action)
	require.Zero(t, fs.SameAccountRetryCount[100], "超预算时不应原地重试")
	require.Equal(t, 1, fs.SwitchCount, "应直接切换账号")
	require.Contains(t, fs.FailedAccountIDs, int64(100))
}

func TestHandleFailoverError_RetryAfterWithinBudgetRetriesSameAccount(t *testing.T) {
	mock := &mockTempUnscheduler{}
	fs := NewFailoverState(3, false)
	err := newTestFailoverErr(http.StatusTooManyRequests, true, false)
	err.RetryAfter = 2 * time.Second

	action := fs.HandleFailoverError(context.Background(), mock, 101, service.PlatformOpenAI, 3, err)

	require.Equal(t, FailoverContinue, action)
	require.Equal(t, 1, fs.SameAccountRetryCount[101], "预算内应保留原地重试")
	require.Zero(t, fs.SwitchCount)
}
