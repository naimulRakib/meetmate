// Package mail sends the one-time code.
package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/smtp"
	"strings"
	"time"

	"meetmate/internal/config"
)

// Sender delivers a code. campus is only used by the dev sender.
type Sender interface {
	SendCode(ctx context.Context, to, campus, code string) error
}

// Terminal is the dev sender. It prints the code and never the address.
type Terminal struct{ Out io.Writer }

func (t Terminal) SendCode(_ context.Context, _, campus, code string) error {
	_, err := fmt.Fprintf(t.Out, "DEV code for a %s mail: %s\n", campus, code)
	return err
}

// SMTP sends real mail over TLS (port 465) or STARTTLS (any other port).
type SMTP struct{ config.SMTP }

// ErrSend carries no detail: server replies often repeat the address.
var ErrSend = errors.New("mail could not be sent")

func (s SMTP) SendCode(ctx context.Context, to, _, code string) error {
	if strings.ContainsAny(to+s.From, "\r\n") {
		return ErrSend
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return fmt.Errorf("%w: connect", ErrSend)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	tlsConf := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.Port == "465" {
		conn = tls.Client(conn, tlsConf)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("%w: greeting", ErrSend)
	}
	defer c.Close()
	if s.Port != "465" {
		if err := c.StartTLS(tlsConf); err != nil {
			return fmt.Errorf("%w: starttls", ErrSend)
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return fmt.Errorf("%w: login", ErrSend)
		}
	}
	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("%w: sender refused", ErrSend)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("%w: recipient refused", ErrSend)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("%w: data", ErrSend)
	}
	fmt.Fprintf(w, "From: MeetMate <%s>\r\nTo: <%s>\r\nSubject: MeetMate code: %s\r\nDate: %s\r\n"+
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n"+
		"তোমার MeetMate code: %s\r\n৫ মিনিট পর্যন্ত কাজ করবে। তুমি না চাইলে এই mail নিয়ে কিছু করতে হবে না।\r\n\r\n"+
		"Your MeetMate code: %s (valid for 5 minutes).\r\n",
		s.From, to, code, time.Now().Format(time.RFC1123Z), code, code)
	if err := w.Close(); err != nil {
		return fmt.Errorf("%w: message refused", ErrSend)
	}
	return c.Quit()
}
