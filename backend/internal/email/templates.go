package email

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"strings"
)

// layout wraps every email. html/template escapes each value inserted with
// {{.}} for its context (text, attribute or URL).
var layout = template.Must(template.New("layout").Parse(`<div style="font-family: sans-serif; max-width: 500px;">
<div style="text-align:center; margin-bottom:16px;"><img src="cid:cartlylogo" alt="Cartly" style="height:48px; border-radius:6px;"></div>
{{template "content" .}}
</div>`))

func page(content string) *template.Template {
	return template.Must(template.Must(layout.Clone()).Parse(`{{define "content"}}` + content + `{{end}}`))
}

const button = `background:#163832; color:#fff; padding:10px 24px; text-decoration:none; border-radius:6px; display:inline-block;`

var (
	welcomeTmpl = page(`<h2 style="color: #163832;">Welcome to Cartly, {{.Name}}!</h2>
<p>Your account has been created successfully. You're all set to get started.</p>
<p style="text-align:center; margin: 24px 0;"><a href="{{.Link}}" style="` + button + `">Get Started</a></p>
<p style="color: #888; font-size: 13px;">If you didn't create this account, you can safely ignore this email.</p>`)

	orderTmpl = page(`<h2 style="color: #163832;">Thanks for your order, {{.Name}}!</h2>
<p>Your order <strong>#{{.OrderID}}</strong> has been placed successfully.</p>
<p><strong>Total: ${{.Total}}</strong></p>
<p>We'll notify you once your order status changes.</p>`)

	resetTmpl = page(`<h2 style="color: #163832;">Reset Your Password</h2>
<p>We received a request to reset your password. Click the button below to choose a new one.</p>
<p style="text-align:center; margin: 24px 0;"><a href="{{.Link}}" style="` + button + `">Reset Password</a></p>
<p style="color: #888; font-size: 13px;">This link will expire in 1 hour. If you didn't request this, you can safely ignore this email.</p>`)

	verifyTmpl = page(`<h2 style="color: #163832;">Confirm your email address</h2>
<p>Please confirm that this is your email address, so you can open a store or place orders on Cartly.</p>
<p style="text-align:center; margin: 24px 0;"><a href="{{.Link}}" style="` + button + `">Confirm Email</a></p>
<p style="color: #888; font-size: 13px;">This link expires in 24 hours. If you didn't create a Cartly account, you can safely ignore this email.</p>`)
)

func render(t *template.Template, data any) string {
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		// Templates are fixed at compile time; data are plain strings.
		panic(fmt.Sprintf("email template: %v", err))
	}
	return b.String()
}

// Welcome is sent after registration. loginPath is "/login" or similar.
func (s *Sender) Welcome(name, loginPath string) Message {
	return Message{
		Subject: "Welcome to Cartly!",
		HTML:    render(welcomeTmpl, map[string]string{"Name": name, "Link": s.link(loginPath)}),
	}
}

// OrderConfirmation is sent after an order is placed. total is the exact
// amount as text, e.g. "59.98".
func OrderConfirmation(name, orderID, total string) Message {
	return Message{
		Subject: "Order Confirmation - #" + orderID,
		HTML:    render(orderTmpl, map[string]string{"Name": name, "OrderID": orderID, "Total": total}),
	}
}

// PasswordReset carries the single-use reset link.
func PasswordReset(link string) Message {
	return Message{
		Subject: "Reset Your Cartly Password",
		HTML:    render(resetTmpl, map[string]string{"Link": link}),
	}
}

// VerifyEmail carries the single-use link that confirms an address.
func VerifyEmail(link string) Message {
	return Message{
		Subject: "Confirm your Cartly email address",
		HTML:    render(verifyTmpl, map[string]string{"Link": link}),
	}
}

func (s *Sender) link(path string) string {
	base := "http://localhost:5173"
	if s != nil && s.cfg.FrontendURL != "" {
		base = s.cfg.FrontendURL
	}
	return strings.TrimRight(base, "/") + path
}

// writeBase64Lines writes base64 in 76-character lines, as MIME requires.
func writeBase64Lines(w io.Writer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		io.WriteString(w, enc[:76]+"\r\n")
		enc = enc[76:]
	}
	io.WriteString(w, enc+"\r\n")
}
