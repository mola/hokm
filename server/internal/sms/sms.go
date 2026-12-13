// Package sms sends one-time codes. The Asanak HTTP API is the same one the
// existing tracker OTP service uses, so the same account and source number work.
package sms

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const asanakURL = "https://panel.asanak.com/webservice/v2rest/sendsms"

// Sender delivers a login code. A nil Sender means "no SMS configured": the
// server then returns the code in the response for development.
type Sender interface {
	SendCode(phone, code string) error
	// Configured reports whether real messages will be delivered.
	Configured() bool
}

// Asanak talks to panel.asanak.com.
type Asanak struct {
	Username string
	Password string
	Source   string
	HTTP     *http.Client
}

// NewAsanak returns a sender, or nil when credentials are missing.
func NewAsanak(username, password, source string) *Asanak {
	if !Configured(username, password, source) {
		return nil
	}
	return &Asanak{
		Username: username,
		Password: password,
		Source:   source,
		HTTP:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *Asanak) Configured() bool { return a != nil }

// Configured reports whether the credentials are real. The default config ships
// the word ENTER_YOUR_… as a placeholder, and that must never be mistaken for a
// working account.
func Configured(username, password, source string) bool {
	for _, v := range []string{username, password, source} {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || strings.HasPrefix(trimmed, "ENTER_YOUR_") {
			return false
		}
	}
	return true
}

// SendCode sends the standard login message.
func (a *Asanak) SendCode(phone, code string) error {
	message := fmt.Sprintf("کد ورود شما به حکم: %s\nاین کد را به کسی ندهید.", code)

	data := url.Values{}
	data.Set("username", a.Username)
	data.Set("password", a.Password)
	data.Set("source", a.Source)
	data.Set("destination", phone)
	data.Set("message", message)

	req, err := http.NewRequest(http.MethodPost, asanakURL, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("sms: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("sms: send: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sms: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
