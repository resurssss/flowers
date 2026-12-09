// Package rabbitmq connects services to RabbitMQ (section 7a of the board).
//
// Topology (declared by every service on every (re)connect, with identical
// arguments, so an event is never published to a queue that does not exist yet):
//
//   - exchange bloomy.events, type topic; routing key = event type
//   - one durable quorum queue per service (ServiceQueues) with dead letter
//     exchange bloomy.dlx; dead messages land in queue bloomy.dlq
//   - Order replicas also create a temporary exclusive queue each, for SSE
//
// Retries are counted by the library, not by the broker. If a handler fails,
// the consumer waits 1 s, publishes the message back to the same queue with the
// header x-retry-count + 1 and acknowledges the original. After MaxRetries (2)
// retries, that is 3 attempts in total, it nacks with requeue=false and the
// broker moves the message to the DLQ. Why not x-delivery-limit with
// nack(requeue=true): checked on RabbitMQ 4.4, such a nack only raises
// x-acquired-count, the limit never fires and the message loops forever.
//
// amqp091-go does not reconnect by itself: Manager watches the connection,
// reconnects with a growing pause (up to 30 s) and declares everything again.
package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"bloomy.local/pkg/correlation"
	"bloomy.local/pkg/events"
)

const (
	Exchange     = "bloomy.events"
	DeadExchange = "bloomy.dlx"
	DeadQueue    = "bloomy.dlq"
	MaxRetries   = 2 // first attempt + 2 retries = 3 attempts, then the DLQ
	RetryPause   = time.Second
	RetryHeader  = "x-retry-count"
	maxReconnect = 30 * time.Second
)

// Service queue names.
const (
	QueueCatalog = "catalog.events"
	QueuePayment = "payment.events"
	QueueOrder   = "order.events"
)

// ServiceQueues: who listens to what (board, section 7a). Copies of one service
// share its queue. Account has no queue: it neither publishes nor consumes
// events. order.status_changed is not here: every Order copy gets it through its
// own temporary queue (ConsumeTemporary) and pushes it to SSE.
var ServiceQueues = map[string][]string{
	QueueCatalog: {events.OrderPaid, events.OrderCancelled, events.CatalogItemChanged},
	QueuePayment: {events.OrderCancelled},
	QueueOrder:   {events.PaymentSucceeded, events.PaymentFailed, events.PaymentRefunded},
}

// Handler processes one event. Return nil to acknowledge it; an error means
// "try again" (and, after the retries, the dead letter queue).
type Handler func(ctx context.Context, env events.Envelope) error

// ErrNotConnected is returned by Publish while the broker is unreachable.
var ErrNotConnected = errors.New("rabbitmq: not connected")

type consumer struct {
	queue     string   // service queue name; empty for a temporary queue
	keys      []string // routing keys of a temporary queue
	handler   Handler
	prefetch  int
	temporary bool
}

// Manager owns the connection. Create it, register consumers, Start it.
type Manager struct {
	url string
	log *slog.Logger

	consumers []consumer

	pubMu sync.Mutex // a channel with confirms is not safe for concurrent publishing
	pubCh *amqp.Channel

	cancel context.CancelFunc
	done   chan struct{}
	conn   chan struct{} // closed when the first connection is up
	once   sync.Once
}

func NewManager(url string, log *slog.Logger) *Manager {
	return &Manager{url: url, log: log, done: make(chan struct{}), conn: make(chan struct{})}
}

// Consume registers a handler for one of the service queues. Call before Start.
func (m *Manager) Consume(queue string, h Handler) error {
	if _, ok := ServiceQueues[queue]; !ok {
		return fmt.Errorf("rabbitmq: unknown service queue %q", queue)
	}
	m.consumers = append(m.consumers, consumer{queue: queue, handler: h, prefetch: 10})
	return nil
}

// ConsumeTemporary registers a handler on a private queue that lives only while
// the connection does (exclusive, auto-delete, classic: a quorum queue cannot be
// exclusive). Order replicas use it for SSE: every replica must get every
// order.status_changed. Recreated after a reconnect. Call before Start.
func (m *Manager) ConsumeTemporary(routingKeys []string, h Handler) {
	m.consumers = append(m.consumers, consumer{keys: routingKeys, handler: h, prefetch: 50, temporary: true})
}

// Start connects in the background and returns at once: a service must start
// even when the broker is down (the outbox just keeps the events).
func (m *Manager) Start(ctx context.Context) {
	ctx, m.cancel = context.WithCancel(ctx)
	go func() {
		defer close(m.done)
		m.run(ctx)
	}()
}

// WaitConnected blocks until the first connection is up (for tests and tools).
func (m *Manager) WaitConnected(ctx context.Context) error {
	select {
	case <-m.conn:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown stops consumers and closes the connection.
func (m *Manager) Shutdown(ctx context.Context) error {
	if m.cancel != nil {
		m.cancel()
	}
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) run(ctx context.Context) {
	pause := time.Second
	for ctx.Err() == nil {
		connected, err := m.serve(ctx)
		if ctx.Err() != nil {
			return
		}
		if connected {
			pause = time.Second
		}
		m.log.WarnContext(ctx, "rabbitmq connection lost, reconnecting", "error", err, "pause", pause.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		pause = min(pause*2, maxReconnect)
	}
}

// serve opens a connection, declares the topology, starts consumers and blocks
// until the connection drops or ctx ends.
func (m *Manager) serve(ctx context.Context) (connected bool, err error) {
	conn, err := amqp.Dial(m.url)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))

	if err := declareTopology(conn); err != nil {
		return false, err
	}

	pubCh, err := conn.Channel()
	if err != nil {
		return false, err
	}
	if err := pubCh.Confirm(false); err != nil {
		return false, err
	}
	m.pubMu.Lock()
	m.pubCh = pubCh
	m.pubMu.Unlock()
	defer func() {
		m.pubMu.Lock()
		m.pubCh = nil
		m.pubMu.Unlock()
	}()

	var wg sync.WaitGroup
	for _, c := range m.consumers {
		deliveries, err := m.startConsumer(conn, c)
		if err != nil {
			conn.Close()
			wg.Wait()
			return true, err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.consume(ctx, c, deliveries)
		}()
	}
	m.log.InfoContext(ctx, "rabbitmq connected", "consumers", len(m.consumers))
	m.once.Do(func() { close(m.conn) })

	select {
	case e := <-closed:
		wg.Wait()
		if e != nil {
			return true, e
		}
		return true, errors.New("connection closed")
	case <-ctx.Done():
		conn.Close()
		wg.Wait()
		return true, nil
	}
}

func queueArgs() amqp.Table {
	return amqp.Table{
		"x-queue-type":           "quorum",
		"x-dead-letter-exchange": DeadExchange,
	}
}

// declareTopology declares the exchanges, all service queues and the DLQ.
func declareTopology(conn *amqp.Connection) error {
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := ch.ExchangeDeclare(Exchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange: %w", err)
	}
	if err := ch.ExchangeDeclare(DeadExchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead letter exchange: %w", err)
	}
	// Dead messages keep their routing key, "#" catches all of them.
	if _, err := ch.QueueDeclare(DeadQueue, true, false, false, false, amqp.Table{"x-queue-type": "quorum"}); err != nil {
		return fmt.Errorf("declare dlq: %w", err)
	}
	if err := ch.QueueBind(DeadQueue, "#", DeadExchange, false, nil); err != nil {
		return fmt.Errorf("bind dlq: %w", err)
	}
	for name, keys := range ServiceQueues {
		if _, err := ch.QueueDeclare(name, true, false, false, false, queueArgs()); err != nil {
			return fmt.Errorf("declare queue %s: %w", name, err)
		}
		for _, k := range keys {
			if err := ch.QueueBind(name, k, Exchange, false, nil); err != nil {
				return fmt.Errorf("bind queue %s: %w", name, err)
			}
		}
	}
	return nil
}

func (m *Manager) startConsumer(conn *amqp.Connection, c consumer) (<-chan amqp.Delivery, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}
	if err := ch.Qos(c.prefetch, 0, false); err != nil {
		return nil, err
	}
	name := c.queue
	if c.temporary {
		q, err := ch.QueueDeclare("", false, true, true, false, nil)
		if err != nil {
			return nil, fmt.Errorf("declare temporary queue: %w", err)
		}
		name = q.Name
		for _, k := range c.keys {
			if err := ch.QueueBind(name, k, Exchange, false, nil); err != nil {
				return nil, fmt.Errorf("bind temporary queue: %w", err)
			}
		}
	}
	return ch.Consume(name, "", false, c.temporary, false, false, nil)
}

func (m *Manager) consume(ctx context.Context, c consumer, deliveries <-chan amqp.Delivery) {
	for d := range deliveries {
		mctx := ctx
		if id, ok := d.Headers[correlation.MessageHeader].(string); ok && id != "" {
			mctx = correlation.WithID(mctx, id)
		} else {
			mctx = correlation.Ensure(mctx)
		}
		err := m.handle(mctx, c, d)
		if err == nil {
			_ = d.Ack(false)
			continue
		}
		attempt := retryCount(d.Headers)
		m.log.ErrorContext(mctx, "event handler failed", "queue", c.queue, "routing_key", d.RoutingKey,
			"attempt", attempt+1, "max_attempts", MaxRetries+1, "error", err)
		if c.temporary {
			_ = d.Nack(false, false) // temporary queues have no retries and no DLX
			continue
		}
		select { // pause before the retry, so it is not instant
		case <-time.After(RetryPause):
		case <-ctx.Done():
		}
		if attempt >= MaxRetries {
			m.log.ErrorContext(mctx, "event goes to the dead letter queue", "queue", c.queue, "routing_key", d.RoutingKey)
			_ = d.Nack(false, false) // requeue=false: the broker dead-letters it to bloomy.dlx
			continue
		}
		if err := m.republish(mctx, c.queue, d, attempt+1); err != nil {
			m.log.ErrorContext(mctx, "retry publish failed, returning the message", "error", err)
			_ = d.Nack(false, true)
			continue
		}
		_ = d.Ack(false)
	}
}

func retryCount(h amqp.Table) int {
	switch v := h[RetryHeader].(type) {
	case int32:
		return int(v)
	case int64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// republish puts the message back into the same queue (default exchange, the
// queue name as the routing key) with a new retry count and waits for the
// broker's confirmation. A crash between this and the Ack gives a duplicate,
// which the inbox drops.
func (m *Manager) republish(ctx context.Context, queue string, d amqp.Delivery, retry int) error {
	headers := amqp.Table{}
	for k, v := range d.Headers {
		headers[k] = v
	}
	headers[RetryHeader] = int32(retry)
	m.pubMu.Lock()
	defer m.pubMu.Unlock()
	if m.pubCh == nil {
		return ErrNotConnected
	}
	conf, err := m.pubCh.PublishWithDeferredConfirmWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType:  d.ContentType,
		DeliveryMode: amqp.Persistent,
		MessageId:    d.MessageId,
		Type:         d.Type,
		Timestamp:    d.Timestamp,
		Headers:      headers,
		Body:         d.Body,
	})
	if err != nil {
		return err
	}
	ok, err := conf.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("rabbitmq: broker did not confirm the retry")
	}
	return nil
}

func (m *Manager) handle(ctx context.Context, c consumer, d amqp.Delivery) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("handler panic: %v", v)
		}
	}()
	var env events.Envelope
	if err := json.Unmarshal(d.Body, &env); err != nil {
		return fmt.Errorf("bad event body: %w", err)
	}
	return c.handler(ctx, env)
}

// Publish sends the event and waits for the broker's confirmation. It returns
// ErrNotConnected while there is no connection; the outbox worker retries.
func (m *Manager) Publish(ctx context.Context, routingKey string, env events.Envelope) error {
	body, err := json.Marshal(env)
	if err != nil {
		return err
	}
	m.pubMu.Lock()
	defer m.pubMu.Unlock()
	if m.pubCh == nil {
		return ErrNotConnected
	}
	conf, err := m.pubCh.PublishWithDeferredConfirmWithContext(ctx, Exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    env.EventID,
		Type:         env.EventType,
		Timestamp:    env.OccurredAt,
		Headers:      amqp.Table{correlation.MessageHeader: env.CorrelationID},
		Body:         body,
	})
	if err != nil {
		return err
	}
	ok, err := conf.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("rabbitmq: broker did not confirm the message")
	}
	return nil
}
