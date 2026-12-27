package pointer

import (
	"context"
	"testing"
	"time"

	"github.com/cozy/cozy-stack/pkg/config/config"
	"github.com/cozy/cozy-stack/tests/testutils"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
)

// The workers of the queue apply the instances of a batch at once: an
// instance whose pointers are locked does not hold the next one.
func TestABatchAppliesItsInstancesAtOnce(t *testing.T) {
	first := pointerInstance(t)
	second := testutils.NewSetup(t, t.Name()+"second").GetTestInstance()
	installPointerApp(t, second, "docsng", docsMime)
	mu := config.Lock().LongOperation(first, "pointers")
	require.NoError(t, mu.Lock())
	locked := true
	defer func() {
		if locked {
			mu.Unlock()
		}
	}()

	h := commandHandler{senders: testHandler.senders, workers: 2}
	at := time.Now().UTC()
	done := make(chan error, 1)
	go func() {
		done <- h.Handle(context.Background(), amqp.Delivery{RoutingKey: RoutingKeyBatch, UserId: testSender,
			Body: batchOf(ensureAt(first, "doc", "First.docs-note", at), ensureAt(second, "doc", "Second.docs-note", at))})
	}()
	require.Eventually(t, func() bool { return len(pointersOf(t, second, "doc")) == 1 }, 10*time.Second, 50*time.Millisecond,
		"the second instance is applied while the first one waits")
	require.Empty(t, pointersOf(t, first, "doc"))

	mu.Unlock()
	locked = false
	require.NoError(t, <-done)
	require.Len(t, pointersOf(t, first, "doc"), 1)
}

// The queue of the commands sets its workers, 1 when it sets none.
func TestTheQueueSetsItsWorkers(t *testing.T) {
	conf := &config.Config{PointerCommands: true}
	require.Equal(t, 1, commandHandlerOf(conf, nil).(commandHandler).workers)

	conf.RabbitMQ = config.RabbitMQ{Exchanges: []config.RabbitExchange{{Name: "drive", Queues: []config.RabbitQueue{
		{Name: "other", Workers: 3}, {Name: Queue, Workers: 8},
	}}}}
	require.Equal(t, 8, commandHandlerOf(conf, nil).(commandHandler).workers)
}
