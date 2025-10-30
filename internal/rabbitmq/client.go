package rabbitmq

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "time"

    amqp "github.com/rabbitmq/amqp091-go"
)

// Client wraps an AMQP connection/channel and ensures exchange/queue exist.
type Client struct {
    conn     *amqp.Connection
    ch       *amqp.Channel
    exchange string
    queue    string
}

func New(url, exchange, queue string) (*Client, error) {
    conn, err := amqp.Dial(url)
    if err != nil {
        return nil, err
    }
    ch, err := conn.Channel()
    if err != nil {
        conn.Close()
        return nil, err
    }
    if err := ch.ExchangeDeclare(exchange, "fanout", true, false, false, false, nil); err != nil {
        ch.Close()
        conn.Close()
        return nil, err
    }
    q, err := ch.QueueDeclare(queue, true, false, false, false, nil)
    if err != nil {
        ch.Close()
        conn.Close()
        return nil, err
    }
    if err := ch.QueueBind(q.Name, "", exchange, false, nil); err != nil {
        ch.Close()
        conn.Close()
        return nil, err
    }
    return &Client{conn: conn, ch: ch, exchange: exchange, queue: q.Name}, nil
}

func (c *Client) Close() {
    if c == nil {
        return
    }
    if c.ch != nil {
        _ = c.ch.Close()
    }
    if c.conn != nil {
        _ = c.conn.Close()
    }
}

// PublishJSON publishes a JSON-encoded message to the exchange.
func (c *Client) PublishJSON(ctx context.Context, v any) error {
    b, err := json.Marshal(v)
    if err != nil {
        return err
    }
    return c.ch.PublishWithContext(ctx, c.exchange, "", false, false, amqp.Publishing{
        ContentType:  "application/json",
        Body:         b,
        DeliveryMode: amqp.Persistent,
        Timestamp:    time.Now(),
    })
}

// Consume starts consuming messages from the queue.
func (c *Client) Consume(consumer string) (<-chan amqp.Delivery, error) {
    msgs, err := c.ch.Consume(c.queue, consumer, true, false, false, false, nil)
    if err != nil {
        return nil, err
    }
    return msgs, nil
}

// LogConsume is a helper for workers to log consumed messages.
func (c *Client) LogConsume(ctx context.Context, consumer string) error {
    msgs, err := c.Consume(consumer)
    if err != nil {
        return err
    }
    for {
        select {
        case m, ok := <-msgs:
            if !ok {
                return fmt.Errorf("channel closed")
            }
            log.Printf("[geofence_alert] %s", string(m.Body))
        case <-ctx.Done():
            return ctx.Err()
        }
    }
}
