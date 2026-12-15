// Package email sends Cartly's transactional emails.
//
// Messages are built from html/template, which escapes everything users
// typed (names, links), so a name like <a href="evil">Verify</a> shows as
// text instead of becoming a phishing link sent from Cartly's address.
// Recipient addresses are validated so a line break cannot add headers such
// as Bcc. Sending has timeouts and retries, runs in the background with a
// cap on concurrent sends, and is skipped when SMTP is not configured.
package email

import (
	"bytes"
	"context"
	"crypto/tls"
	_ "embed"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"sync"
	"time"

	zlog "github.com/rs/zerolog/log"
)

//go:embed logo.jpg
var logo []byte

// Config holds the SMTP settings and the website address used in links.
type Config struct {
	Host        string // e.g. smtp.gmail.com
	Port        string // 587 (STARTTLS)
	Username    string // also the From address
	Password    string
	FrontendURL string
}

// Message is a rendered email.
type Message struct {
	Subject string
	HTML    string
}

// sendFunc delivers raw bytes; replaced in tests.
type sendFunc func(ctx context.Context, cfg Config, to string, raw []byte) error

// Sender sends emails. A nil *Sender or one without credentials sends
// nothing, so tests and local setups need no SMTP server.
type Sender struct {
	cfg      Config
	send     sendFunc
	attempts int
	backoff  time.Duration
	timeout  time.Duration
	// queue holds emails waiting to be sent; workers send them one by one.
	queue   chan job
	start   sync.Once
	pending sync.WaitGroup
	// capture, when set, receives each message instead of a real send
	// (tests only; see NewCapturingSender).
	capture func(to string, msg Message)
}

func NewSender(cfg Config) *Sender {
	return &Sender{
		cfg:      cfg,
		send:     smtpSend,
		attempts: 3,
		backoff:  2 * time.Second,
		timeout:  15 * time.Second,
		queue:    make(chan job, queueSize),
	}
}

const (
	// queueSize is how many emails can wait at once. A burst (a sale, many
	// sign-ups) waits here instead of being dropped.
	queueSize = 1000
	// workers is how many emails are sent at the same time.
	workers = 10
)

type job struct {
	to   string
	msg  Message
	kind string
}

// Enabled reports whether SMTP credentials are configured.
func (s *Sender) Enabled() bool {
	return s != nil && s.cfg.Username != "" && s.cfg.Password != "" && s.cfg.Host != ""
}

// ValidAddress checks that addr is one plain email address with no line
// breaks or display name.
func ValidAddress(addr string) error {
	if strings.ContainsAny(addr, "\r\n") {
		return errors.New("email address contains a line break")
	}
	a, err := mail.ParseAddress(addr)
	if err != nil || a.Address != addr || a.Name != "" {
		return errors.New("email address is not valid")
	}
	return nil
}

// Send delivers msg, retrying temporary failures with a growing delay.
// Permanent failures (bad address, rejected login) are not retried.
func (s *Sender) Send(ctx context.Context, to string, msg Message) error {
	if !s.Enabled() {
		return nil
	}
	if err := ValidAddress(to); err != nil {
		return err
	}
	if s.capture != nil {
		s.capture(to, msg)
		return nil
	}
	raw, err := build(s.cfg.Username, to, msg)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 1; attempt <= s.attempts; attempt++ {
		actx, cancel := context.WithTimeout(ctx, s.timeout)
		lastErr = s.send(actx, s.cfg, to, raw)
		cancel()
		if lastErr == nil || !temporary(lastErr) || attempt == s.attempts {
			break
		}
		select {
		case <-time.After(s.backoff * time.Duration(1<<(attempt-1))):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return lastErr
}

// SendAsync queues the email so a slow mail server never delays the
// user's request. Up to queueSize emails wait while workers send them; only
// if that many are already waiting is the email dropped, with an error log.
func (s *Sender) SendAsync(to string, msg Message, kind string) {
	if !s.Enabled() {
		return
	}
	s.start.Do(func() {
		for range workers {
			go s.work()
		}
	})
	s.pending.Add(1)
	select {
	case s.queue <- job{to: to, msg: msg, kind: kind}:
	default:
		s.pending.Done()
		zlog.Error().Str("kind", kind).Int("queued", len(s.queue)).Msg("email queue full, email not sent")
	}
}

func (s *Sender) work() {
	for j := range s.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		if err := s.Send(ctx, j.to, j.msg); err != nil {
			zlog.Error().Err(err).Str("kind", j.kind).Msg("failed to send email")
		} else {
			zlog.Info().Str("kind", j.kind).Msg("email sent")
		}
		cancel()
		s.pending.Done()
	}
}

// Drain waits until every queued email has been sent or ctx ends, so a
// shutdown doesn't lose password-reset or order emails. It reports whether
// the queue emptied in time.
func (s *Sender) Drain(ctx context.Context) bool {
	if s == nil {
		return true
	}
	done := make(chan struct{})
	go func() { s.pending.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		zlog.Warn().Int("queued", len(s.queue)).Msg("shutdown: emails still waiting were not sent")
		return false
	}
}

// temporary reports whether a failure is worth retrying: network errors
// and SMTP 4xx replies. 5xx replies (bad login, rejected address) are final.
func temporary(err error) bool {
	var tp *textproto.Error
	if errors.As(err, &tp) {
		return tp.Code >= 400 && tp.Code < 500
	}
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded)
}

// build creates a multipart/related message: quoted-printable HTML plus the
// logo, with a random MIME boundary.
func build(from, to string, msg Message) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	hh := textproto.MIMEHeader{}
	hh.Set("Content-Type", "text/html; charset=UTF-8")
	hh.Set("Content-Transfer-Encoding", "quoted-printable")
	part, err := mw.CreatePart(hh)
	if err != nil {
		return nil, err
	}
	qp := quotedprintable.NewWriter(part)
	if _, err := qp.Write([]byte(msg.HTML)); err != nil {
		return nil, err
	}
	qp.Close()

	ih := textproto.MIMEHeader{}
	ih.Set("Content-Type", "image/jpeg")
	ih.Set("Content-Transfer-Encoding", "base64")
	ih.Set("Content-ID", "<cartlylogo>")
	ih.Set("Content-Disposition", "inline")
	part, err = mw.CreatePart(ih)
	if err != nil {
		return nil, err
	}
	writeBase64Lines(part, logo)
	mw.Close()

	var out bytes.Buffer
	fmt.Fprintf(&out, "From: Cartly <%s>\r\n", from)
	fmt.Fprintf(&out, "To: %s\r\n", to)
	fmt.Fprintf(&out, "Subject: %s\r\n", mime.QEncoding.Encode("UTF-8", msg.Subject))
	fmt.Fprintf(&out, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	out.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&out, "Content-Type: multipart/related; boundary=%q\r\n\r\n", mw.Boundary())
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

// smtpSend delivers over STARTTLS with a deadline on the whole exchange.
// net/smtp.SendMail has no timeout, so a stuck server used to hang the
// sending goroutine forever.
func smtpSend(ctx context.Context, cfg Config, to string, raw []byte) error {
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, cfg.Port))
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return errors.New("smtp server does not support STARTTLS; refusing to send the password in clear text")
	}
	if err := c.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err := c.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
		return err
	}
	if err := c.Mail(cfg.Username); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Normalize puts an email address in its stored form: trimmed and in lower
// case, so Ann@Example.com and ann@example.com are the same account.
func Normalize(addr string) string {
	return strings.ToLower(strings.TrimSpace(addr))
}

// NewCapturingSender returns a Sender that hands every message to capture
// instead of sending it. Tests use it to read links the server emails.
func NewCapturingSender(capture func(to string, msg Message)) *Sender {
	s := NewSender(Config{Host: "capture.invalid", Port: "0", Username: "cartly@capture.invalid", Password: "-"})
	s.send = func(_ context.Context, _ Config, to string, raw []byte) error { return nil }
	s.capture = capture
	return s
}
