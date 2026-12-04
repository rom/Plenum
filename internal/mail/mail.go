// Package mail sends Plenum's few e-mails (password reset, invitations and
// share notifications). Senders are pluggable: SMTP in production, a
// logging no-op when SMTP is not configured, and an in-memory fake for
// tests. The Outbox delivers in the background so that request latency
// never depends on (or reveals) whether an e-mail was sent.
package mail

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Message is one e-mail with a plain-text and an HTML body.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// ErrInvalid is returned for messages with header-breaking content.
var ErrInvalid = errors.New("mail: invalid message")

// validate rejects line breaks in header fields (header injection).
func (m Message) validate() error {
	if m.To == "" || strings.ContainsAny(m.To, "\r\n,;<>\"") || !strings.Contains(m.To, "@") || strings.ContainsAny(m.Subject, "\r\n") {
		return ErrInvalid
	}
	return nil
}

// Sender delivers a message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// LogSender is used when SMTP is not configured: it only logs that a
// message was dropped. It never logs bodies, which carry secret links.
type LogSender struct{ Log *slog.Logger }

// Send implements Sender.
func (l LogSender) Send(_ context.Context, m Message) error {
	if err := m.validate(); err != nil {
		return err
	}
	if l.Log != nil {
		l.Log.Info("e-mail not sent: mail is not configured", "to_domain", domainOf(m.To), "subject", m.Subject)
	}
	return nil
}

func domainOf(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 {
		return addr[i+1:]
	}
	return ""
}

// Memory is an in-memory Sender for tests.
type Memory struct {
	mu   sync.Mutex
	msgs []Message
	// Fail, when set, is returned by Send instead of storing the message.
	Fail error
}

// Send implements Sender.
func (m *Memory) Send(_ context.Context, msg Message) error {
	if err := msg.validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return m.Fail
	}
	m.msgs = append(m.msgs, msg)
	return nil
}

// Messages returns a copy of everything sent so far.
func (m *Memory) Messages() []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Message(nil), m.msgs...)
}

// To returns the messages sent to addr.
func (m *Memory) To(addr string) []Message {
	var out []Message
	for _, msg := range m.Messages() {
		if strings.EqualFold(msg.To, addr) {
			out = append(out, msg)
		}
	}
	return out
}

// Reset forgets all messages.
func (m *Memory) Reset() {
	m.mu.Lock()
	m.msgs = nil
	m.mu.Unlock()
}

// Outbox delivers messages asynchronously with bounded concurrency and a
// few retries. Messages that cannot be queued (too many in flight) are
// dropped and logged; e-mail is best effort and every flow that uses it can
// simply be repeated.
type Outbox struct {
	sender   Sender
	log      *slog.Logger
	slots    chan struct{}
	wg       sync.WaitGroup
	attempts int
	backoff  time.Duration
	timeout  time.Duration
	mu       sync.Mutex
	stats    Stats
}

// Stats counts outbox outcomes.
type Stats struct {
	Sent, Failed, Dropped int64
}

// NewOutbox creates an outbox around sender. maxInFlight bounds concurrent
// deliveries (and so memory); timeout bounds each attempt.
func NewOutbox(sender Sender, log *slog.Logger, maxInFlight int, timeout time.Duration) *Outbox {
	if maxInFlight < 1 {
		maxInFlight = 1
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Outbox{sender: sender, log: log, slots: make(chan struct{}, maxInFlight), attempts: 3, backoff: 2 * time.Second, timeout: timeout}
}

// SetSender replaces the sender and the per-attempt timeout (the mail
// settings changed). Deliveries already running finish with the old one.
func (o *Outbox) SetSender(sender Sender, timeout time.Duration) {
	o.mu.Lock()
	o.sender, o.timeout = sender, timeout
	o.mu.Unlock()
}

func (o *Outbox) current() (Sender, time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.sender, o.timeout
}

// SetRetry changes the retry policy (tests).
func (o *Outbox) SetRetry(attempts int, backoff time.Duration) {
	o.attempts, o.backoff = attempts, backoff
}

// Enqueue schedules m for delivery and reports whether it was accepted.
func (o *Outbox) Enqueue(m Message) bool {
	if err := m.validate(); err != nil {
		o.log.Warn("e-mail rejected", "err", err)
		o.count(func(s *Stats) { s.Dropped++ })
		return false
	}
	select {
	case o.slots <- struct{}{}:
	default:
		o.log.Warn("e-mail dropped: outbox full", "to_domain", domainOf(m.To))
		o.count(func(s *Stats) { s.Dropped++ })
		return false
	}
	o.wg.Add(1)
	go func() {
		defer func() { <-o.slots; o.wg.Done() }()
		o.deliver(m)
	}()
	return true
}

func (o *Outbox) deliver(m Message) {
	var err error
	for i := 0; i < o.attempts; i++ {
		if i > 0 {
			time.Sleep(o.backoff * time.Duration(i))
		}
		sender, timeout := o.current()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		err = sender.Send(ctx, m)
		cancel()
		if err == nil {
			o.count(func(s *Stats) { s.Sent++ })
			return
		}
		if errors.Is(err, ErrInvalid) {
			break
		}
	}
	o.count(func(s *Stats) { s.Failed++ })
	o.log.Error("e-mail delivery failed", "to_domain", domainOf(m.To), "err", err)
}

func (o *Outbox) count(f func(*Stats)) {
	o.mu.Lock()
	f(&o.stats)
	o.mu.Unlock()
}

// Stats returns delivery counters.
func (o *Outbox) Stats() Stats {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.stats
}

// Wait blocks until all queued messages are delivered or failed, or the
// timeout passes; it reports whether the outbox drained.
func (o *Outbox) Wait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { o.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}
