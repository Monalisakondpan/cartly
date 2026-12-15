package graph

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"cartly/backend/graph/model"
	"cartly/backend/internal/apperr"
	"cartly/backend/internal/email"
)

// mailbox collects the emails the server sends during a test.
type mailbox struct {
	mu   sync.Mutex
	sent map[string][]email.Message
}

func withMailbox(r *Resolver) *mailbox {
	m := &mailbox{sent: map[string][]email.Message{}}
	r.Mailer = email.NewCapturingSender(func(to string, msg email.Message) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.sent[to] = append(m.sent[to], msg)
	})
	return m
}

// verifyToken waits for the confirmation email to addr and returns its token.
func (m *mailbox) verifyToken(t *testing.T, addr string) string {
	t.Helper()
	for i := 0; i < 100; i++ {
		m.mu.Lock()
		msgs := m.sent[addr]
		m.mu.Unlock()
		for _, msg := range msgs {
			if i := strings.Index(msg.HTML, "/verify-email?token="); i >= 0 {
				rest := msg.HTML[i+len("/verify-email?token="):]
				raw := rest[:strings.IndexAny(rest, `"&`)]
				tok, err := url.QueryUnescape(raw)
				if err != nil {
					t.Fatal(err)
				}
				return tok
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no confirmation email was sent to %s", addr)
	return ""
}

func TestEmailVerification_RequiredBeforeOrdering(t *testing.T) {
	f := newOrderFixture(t, "verifyorder")
	box := withMailbox(f.r)
	mr := &mutationResolver{f.r}
	ctx := context.Background()
	const addr = "verify.me@example.com"
	t.Cleanup(func() {
		f.r.DB.Exec(ctx, `DELETE FROM email_verification_tokens WHERE role = 'customer' AND subject_id IN (SELECT id::text FROM customers WHERE email = $1)`, addr)
		f.r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE role = 'customer' AND subject_id IN (SELECT id::text FROM customers WHERE email = $1)`, addr)
		f.r.DB.Exec(ctx, `DELETE FROM customers WHERE email = $1`, addr)
	})

	reg, err := mr.RegisterCustomer(ctx, model.RegisterCustomerInput{Email: addr, Password: "Right#Pass2026", FullName: "Vera"})
	if err != nil {
		t.Fatal(err)
	}
	cust := contextAsCustomer(reg.Customer.ID)
	mug := f.product(t, "vo-mug", "5.00", 3)
	order := model.NewOrder{StoreID: f.storeID, Items: []*model.OrderItemInput{{ProductID: mug, Quantity: 1}}, Shipping: testAddress()}

	if _, err := mr.CreateOrder(cust, order); !isCode(err, apperr.Forbidden) {
		t.Fatalf("an unconfirmed customer must not order, got %v", err)
	}
	me, err := (&queryResolver{f.r}).Me(cust)
	if err != nil || me.EmailVerified {
		t.Fatalf("me must report the address as unconfirmed, got %+v %v", me, err)
	}
	if _, err := mr.ResendVerificationEmail(cust); !isCode(err, apperr.TooManyRequests) {
		t.Errorf("a second link within a minute must be refused, got %v", err)
	}

	token := box.verifyToken(t, addr)
	if _, err := mr.VerifyEmail(ctx, "not-a-token"); !isCode(err, apperr.BadInput) {
		t.Errorf("a wrong link must be refused, got %v", err)
	}
	if ok, err := mr.VerifyEmail(ctx, token); err != nil || !ok {
		t.Fatalf("confirming failed: %v", err)
	}
	if _, err := mr.VerifyEmail(ctx, token); !isCode(err, apperr.BadInput) {
		t.Errorf("a link works only once, got %v", err)
	}
	if _, err := mr.CreateOrder(cust, order); err != nil {
		t.Fatalf("a confirmed customer must be able to order: %v", err)
	}
}

func TestEmailVerification_NotNeededWithoutEmail(t *testing.T) {
	f := newOrderFixture(t, "verifynomail")
	mr := &mutationResolver{f.r}
	ctx := context.Background()
	const addr = "no.mail@example.com"
	t.Cleanup(func() {
		f.r.DB.Exec(ctx, `DELETE FROM refresh_tokens WHERE role = 'customer' AND subject_id IN (SELECT id::text FROM customers WHERE email = $1)`, addr)
		f.r.DB.Exec(ctx, `DELETE FROM customers WHERE email = $1`, addr)
	})
	reg, err := mr.RegisterCustomer(ctx, model.RegisterCustomerInput{Email: addr, Password: "Right#Pass2026", FullName: "Nia"})
	if err != nil {
		t.Fatal(err)
	}
	me, err := (&queryResolver{f.r}).Me(contextAsCustomer(reg.Customer.ID))
	if err != nil || !me.EmailVerified {
		t.Errorf("a server that can't send email must count addresses as confirmed, got %+v %v", me, err)
	}
}
