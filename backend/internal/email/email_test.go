package email

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

func testSender(send sendFunc) *Sender {
	s := NewSender(Config{Host: "smtp.test", Port: "587", Username: "shop@cartly.test", Password: "pw", FrontendURL: "https://cartly.example"})
	s.send = send
	s.backoff = time.Millisecond
	return s
}

func TestTemplates_EscapeUserInput(t *testing.T) {
	s := testSender(nil)
	evil := `<a href="https://evil.test">Verify your account</a><script>x()</script>`
	for _, html := range []string{s.Welcome(evil, "/login").HTML, OrderConfirmation(evil, "7", "1.00").HTML} {
		if strings.Contains(html, `<a href="https://evil.test">`) || strings.Contains(html, "<script>") {
			t.Errorf("user input became HTML:\n%s", html)
		}
		if !strings.Contains(html, "&lt;a href=") {
			t.Errorf("name should appear as escaped text:\n%s", html)
		}
	}
}

func TestTemplates_LinksUseFrontendURLAndRejectJavascript(t *testing.T) {
	s := testSender(nil)
	if html := s.Welcome("Ann", "/login").HTML; !strings.Contains(html, `href="https://cartly.example/login"`) {
		t.Errorf("welcome link should use FRONTEND_URL:\n%s", html)
	}
	if html := PasswordReset("javascript:alert(1)").HTML; strings.Contains(html, "javascript:") {
		t.Errorf("javascript: URL must be neutralised:\n%s", html)
	}
}

func TestValidAddress(t *testing.T) {
	for _, ok := range []string{"a@b.co", "first.last+tag@example.com"} {
		if err := ValidAddress(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "not-an-email", "victim@x.com\r\nBcc: spam@list.com", "a@b.co\nX: y", "Name <a@b.co>", " a@b.co"} {
		if err := ValidAddress(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSend_RefusesHeaderInjection(t *testing.T) {
	called := false
	s := testSender(func(ctx context.Context, cfg Config, to string, raw []byte) error { called = true; return nil })
	if err := s.Send(context.Background(), "victim@x.com\r\nBcc: everyone@list.com", PasswordReset("https://x/r")); err == nil || called {
		t.Fatal("an address with a line break must never reach the mail server")
	}
}

func TestSend_BuildsValidMIME(t *testing.T) {
	var raw []byte
	s := testSender(func(ctx context.Context, cfg Config, to string, b []byte) error { raw = b; return nil })
	if err := s.Send(context.Background(), "ann@example.com", OrderConfirmation("Zoë", "42", "59.98")); err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if subj, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); subj != "Order Confirmation - #42" {
		t.Errorf("subject = %q", subj)
	}
	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	mr := multipart.NewReader(msg.Body, params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(quotedprintable.NewReader(part))
	if !strings.Contains(string(html), "Zoë") || !strings.Contains(string(html), "$59.98") {
		t.Errorf("html part wrong:\n%s", html)
	}
	if logo, err := mr.NextPart(); err != nil || logo.Header.Get("Content-ID") != "<cartlylogo>" {
		t.Errorf("embedded logo missing: %v", err)
	}
}

func TestSend_RetriesTemporaryFailuresOnly(t *testing.T) {
	calls := 0
	s := testSender(func(ctx context.Context, cfg Config, to string, raw []byte) error {
		calls++
		if calls < 3 {
			return &textproto.Error{Code: 421, Msg: "try again later"}
		}
		return nil
	})
	if err := s.Send(context.Background(), "a@b.co", PasswordReset("https://x")); err != nil || calls != 3 {
		t.Errorf("want success on 3rd attempt, got %v after %d", err, calls)
	}

	calls = 0
	s.send = func(ctx context.Context, cfg Config, to string, raw []byte) error {
		calls++
		return &textproto.Error{Code: 535, Msg: "authentication failed"}
	}
	if err := s.Send(context.Background(), "a@b.co", PasswordReset("https://x")); err == nil || calls != 1 {
		t.Errorf("a rejected login must not be retried: %d calls, %v", calls, err)
	}
}

func TestSend_EachAttemptHasATimeout(t *testing.T) {
	s := testSender(func(ctx context.Context, cfg Config, to string, raw []byte) error {
		<-ctx.Done() // a mail server that never answers
		return ctx.Err()
	})
	s.timeout = 20 * time.Millisecond
	start := time.Now()
	err := s.Send(context.Background(), "a@b.co", PasswordReset("https://x"))
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("hung server: got %v after %v", err, time.Since(start))
	}
}

func TestSender_DisabledSendsNothing(t *testing.T) {
	var nilSender *Sender
	if nilSender.Enabled() || nilSender.Send(context.Background(), "a@b.co", Message{}) != nil {
		t.Error("nil sender must be a no-op")
	}
	nilSender.SendAsync("a@b.co", Message{}, "test") // must not panic
	called := false
	s := NewSender(Config{Host: "smtp.test"})
	s.send = func(context.Context, Config, string, []byte) error { called = true; return nil }
	s.Send(context.Background(), "a@b.co", Message{})
	if called {
		t.Error("sender without credentials must not send")
	}
}

// A burst of emails waits in the queue instead of being dropped, and Drain
// waits for all of them.
func TestSendAsync_BurstIsQueuedNotDropped(t *testing.T) {
	s := NewSender(Config{Host: "smtp.test", Port: "587", Username: "shop@cartly.test", Password: strings.Repeat("p", 2)})
	var mu sync.Mutex
	sent := 0
	release := make(chan struct{})
	s.send = func(context.Context, Config, string, []byte) error {
		<-release // hold every worker busy so emails pile up in the queue
		mu.Lock()
		sent++
		mu.Unlock()
		return nil
	}
	const n = 50 // far more than the 10 workers
	for i := 0; i < n; i++ {
		s.SendAsync("a@b.co", Message{Subject: "hi", HTML: "x"}, "test")
	}
	close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !s.Drain(ctx) {
		t.Fatal("queue did not drain")
	}
	if sent != n {
		t.Errorf("sent %d of %d emails", sent, n)
	}
}
