package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDescribeImagesDoesNotLeakSemaphoreOnCancel(t *testing.T) {
	t.Parallel()
	sem := make(chan struct{}, 8)
	uris := make([]string, 32)
	for i := range uris {
		uris[i] = "data:image/png;base64,YQ=="
	}

	for iter := 0; iter < 100; iter++ {
		ctx, cancel := context.WithCancel(context.Background())
		engine := &AgentEngine{
			imageDescribeSlots: sem,
			imageDescriber: func(context.Context, []byte, string) (string, error) {
				time.Sleep(10 * time.Microsecond)
				return "desc", nil
			},
		}
		go func() {
			time.Sleep(15 * time.Microsecond)
			cancel()
		}()
		engine.describeImages(ctx, uris, nil)
		cancel()
		require.Equal(t, 0, len(sem), "semaphore slot leaked on iteration %d", iter)
	}
}
