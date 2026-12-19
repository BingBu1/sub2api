package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestImageRefundDetachedWorker(t *testing.T) {
	parent := context.WithValue(context.Background(), ctxkey.ClientRequestID, "client")
	for _, async := range []bool{false, true} {
		ctx := parent
		expected := ""
		if async {
			ctx = service.WithImageTaskBilling(ctx, "imgtask_test")
			expected = "image_task:imgtask_test"
		}
		var called bool
		task, _ := wrapUsageRecordTaskContext(ctx, func(worker context.Context) {
			called = true
			require.Equal(t, expected, service.ImageTaskBillingRequestID(worker))
			require.Equal(t, "client", worker.Value(ctxkey.ClientRequestID))
		})
		task(context.Background())
		require.True(t, called)
	}
}
