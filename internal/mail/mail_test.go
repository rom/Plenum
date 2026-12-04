package mail

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryAndLogSender(t *testing.T) {
	m := &Memory{}
	ctx := context.Background()
	if err := m.Send(ctx, Message{To: "A@example.com", Subject: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(m.To("a@example.com")) != 1 || len(m.To("b@example.com")) != 0 || len(m.Messages()) != 1 {
		t.Fatal("memory lookup")
	}
	if err := m.Send(ctx, Message{To: "bad", Subject: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid accepted")
	}
	m.Fail = errors.New("down")
	if err := m.Send(ctx, Message{To: "a@example.com"}); err == nil {
		t.Fatal("fail ignored")
	}
	m.Reset()
	if len(m.Messages()) != 0 {
		t.Fatal("reset")
	}

	var buf bytes.Buffer
	l := LogSender{Log: slog.New(slog.NewTextHandler(&buf, nil))}
	if err := l.Send(ctx, Message{To: "ada@example.com", Subject: "Reset", Text: "SECRET-LINK"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "example.com") || strings.Contains(buf.String(), "SECRET") || strings.Contains(buf.String(), "ada@") {
		t.Fatalf("log sender leaked: %s", buf.String())
	}
	if err := (LogSender{}).Send(ctx, Message{To: "x@y.z"}); err != nil {
		t.Fatal(err)
	}
	if err := (LogSender{}).Send(ctx, Message{To: "x\n@y.z"}); err == nil {
		t.Fatal("invalid accepted")
	}
	if domainOf("nodomain") != "" {
		t.Fatal("domainOf")
	}
}

type flaky struct {
	mu    sync.Mutex
	fails int
	calls int
	block chan struct{}
}

func (f *flaky) Send(ctx context.Context, m Message) error {
	if f.block != nil {
		<-f.block
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls <= f.fails {
		return errors.New("temporary")
	}
	return nil
}

func TestOutbox_RetryAndFail(t *testing.T) {
	f := &flaky{fails: 2}
	o := NewOutbox(f, nil, 4, time.Second)
	o.SetRetry(3, time.Millisecond)
	if !o.Enqueue(Message{To: "a@b.se", Subject: "s"}) || !o.Wait(5*time.Second) {
		t.Fatal("enqueue/wait")
	}
	if st := o.Stats(); st.Sent != 1 || f.calls != 3 {
		t.Fatalf("retry: %+v calls=%d", st, f.calls)
	}
	f2 := &flaky{fails: 100}
	o2 := NewOutbox(f2, nil, 0, time.Second)
	o2.SetRetry(2, time.Millisecond)
	o2.Enqueue(Message{To: "a@b.se", Subject: "s"})
	o2.Wait(5 * time.Second)
	if st := o2.Stats(); st.Failed != 1 || f2.calls != 2 {
		t.Fatalf("give up: %+v", st)
	}
	// Invalid messages are never retried or queued.
	if o2.Enqueue(Message{To: "x", Subject: "s"}) || o2.Stats().Dropped != 1 {
		t.Fatal("invalid queued")
	}
	// ErrInvalid from the sender stops retries at once.
	inv := NewOutbox(senderFunc(func(context.Context, Message) error { return ErrInvalid }), nil, 1, time.Second)
	inv.SetRetry(5, time.Second)
	inv.Enqueue(Message{To: "a@b.se"})
	if !inv.Wait(500*time.Millisecond) || inv.Stats().Failed != 1 {
		t.Fatal("invalid retried")
	}
}

type senderFunc func(context.Context, Message) error

func (f senderFunc) Send(ctx context.Context, m Message) error { return f(ctx, m) }

func TestOutbox_BoundedAndConcurrent(t *testing.T) {
	f := &flaky{block: make(chan struct{})}
	o := NewOutbox(f, nil, 2, time.Second)
	if !o.Enqueue(Message{To: "a@b.se"}) || !o.Enqueue(Message{To: "a@b.se"}) {
		t.Fatal("first two")
	}
	if o.Enqueue(Message{To: "a@b.se"}) {
		t.Fatal("third accepted beyond bound")
	}
	if o.Wait(50 * time.Millisecond) {
		t.Fatal("wait returned while blocked")
	}
	close(f.block)
	if !o.Wait(2 * time.Second) {
		t.Fatal("did not drain")
	}
	if st := o.Stats(); st.Sent != 2 || st.Dropped != 1 {
		t.Fatalf("%+v", st)
	}
	// Many goroutines at once (run with -race).
	var n atomic.Int64
	big := NewOutbox(senderFunc(func(context.Context, Message) error { n.Add(1); return nil }), nil, 1000, time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); big.Enqueue(Message{To: "a@b.se"}) }()
	}
	wg.Wait()
	big.Wait(5 * time.Second)
	if n.Load() != 200 || big.Stats().Sent != 200 {
		t.Fatalf("sent %d", n.Load())
	}
}

func TestRender_AllLanguages(t *testing.T) {
	d := Data{Product: "Plenum <b>", Email: "ada@example.com", Link: "https://plenum.example/reset-password#token=abc&x=1",
		Minutes: 30, Hours: 72, Inviter: `Eve "<script>alert(1)</script>"`, Title: "Q3 <img src=x onerror=alert(1)>\r\nBcc: x@y", Role: "editor"}
	seen := map[string]bool{}
	for _, lang := range Languages {
		for _, k := range []Kind{KindReset, KindInvite, KindShared, KindScheduleInvite, KindScheduleReminder, KindScheduleStart} {
			m := Render(k, lang, d)
			if m.Subject == "" || strings.ContainsAny(m.Subject, "\r\n") {
				t.Errorf("%s/%s subject %q", lang, k, m.Subject)
			}
			if seen[m.Subject] {
				t.Errorf("%s/%s subject not translated: %q", lang, k, m.Subject)
			}
			seen[m.Subject] = true
			if !strings.Contains(m.Text, d.Link) || !strings.Contains(m.HTML, "https://plenum.example/reset-password#token=abc&amp;x=1") {
				t.Errorf("%s/%s link missing", lang, k)
			}
			if strings.Contains(m.HTML, "<script") || strings.Contains(m.HTML, "<img") || strings.Contains(m.HTML, "<b>") {
				t.Errorf("%s/%s HTML not escaped: %s", lang, k, m.HTML)
			}
			// No tracking pixels or remote resources: the only URL is the link.
			if strings.Count(m.HTML, "https://") != 3 || strings.Contains(m.HTML, "src=\"") || strings.Contains(m.HTML, "http://") {
				t.Errorf("%s/%s remote resources in HTML", lang, k)
			}
			if !strings.Contains(m.HTML, `lang="`+lang+`"`) {
				t.Errorf("%s/%s lang attribute", lang, k)
			}
			for _, ph := range []string{"{product}", "{email}", "{minutes}", "{hours}", "{inviter}", "{title}", "{role}", "{when}"} {
				if strings.Contains(m.Text+m.HTML+m.Subject, ph) {
					t.Errorf("%s/%s unreplaced %s", lang, k, ph)
				}
			}
			switch k {
			case KindReset:
				if !strings.Contains(m.Text, "30") || !strings.Contains(m.Text, "ada@example.com") {
					t.Errorf("%s reset body %q", lang, m.Text)
				}
			case KindInvite:
				if !strings.Contains(m.Text, "72") || !strings.Contains(m.Text, "Eve") {
					t.Errorf("%s invite body %q", lang, m.Text)
				}
			case KindShared:
				if !strings.Contains(m.Subject, "Q3") || strings.Contains(m.Text, "editor.") && lang != "en" {
					t.Errorf("%s shared %q / %q", lang, m.Subject, m.Text)
				}
			}
		}
	}
	// Schedule e-mails carry the start, a calendar link and an
	// unsubscribe link, escaped like everything else.
	for _, lang := range Languages {
		m := Render(KindScheduleReminder, lang, Data{Product: "Plenum", Title: "Retro", When: "2027-03-01 10:00 (Europe/Stockholm)",
			Link: "https://p.example/j/123", Calendar: "https://p.example/api/v1/schedule-ics?t=a&b", Unsubscribe: "https://p.example/unsubscribe#t=x\"<"})
		if !strings.Contains(m.Subject, "2027-03-01 10:00") || !strings.Contains(m.Text, "https://p.example/api/v1/schedule-ics?t=a&b") ||
			!strings.Contains(m.HTML, "schedule-ics?t=a&amp;b") || !strings.Contains(m.HTML, "#t=x&#34;&lt;") || strings.Contains(m.HTML, `x"<`) {
			t.Errorf("%s schedule reminder: %q\n%s", lang, m.Subject, m.HTML)
		}
	}
	// Unknown language falls back to English; unknown role is shown as is.
	m := Render(KindShared, "xx", Data{Role: "custom", Title: strings.Repeat("é", 300)})
	if !strings.Contains(m.Text, "custom") || !strings.Contains(m.HTML, `lang="en"`) || len([]rune(m.Subject)) > 260 {
		t.Fatalf("fallback: %q", m.Subject)
	}
}

// The mail settings changed: later messages go through the new sender.
func TestOutbox_SetSender(t *testing.T) {
	old, next := &flaky{}, &flaky{}
	o := NewOutbox(old, nil, 2, time.Second)
	o.Enqueue(Message{To: "a@b.se", Subject: "s"})
	o.Wait(time.Second)
	o.SetSender(next, 2*time.Second)
	o.Enqueue(Message{To: "a@b.se", Subject: "s"})
	o.Wait(time.Second)
	if old.calls != 1 || next.calls != 1 {
		t.Fatalf("old %d next %d", old.calls, next.calls)
	}
	if _, to := o.current(); to != 2*time.Second {
		t.Fatal(to)
	}
}
