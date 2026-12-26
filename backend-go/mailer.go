package main

import (
	"fmt"
	"log"
	"net"
	"net/smtp"
	"os"
)

// sendLink mails a one-time account link when SMTP_HOST is set; otherwise the
// operator reads it from the log. Sending is async so response time doesn't
// reveal whether an address exists.
func sendLink(to, subject, intro, link string) {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		log.Printf("%s for %s (SMTP not configured): %s", subject, to, link)
		return
	}
	from := getenv("SMTP_FROM", os.Getenv("SMTP_USER"))
	var auth smtp.Auth
	if user := os.Getenv("SMTP_USER"); user != "" {
		auth = smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n\r\n%s\r\n",
		from, to, subject, intro, link)
	addr := net.JoinHostPort(host, getenv("SMTP_PORT", "587"))
	go func() {
		if err := smtp.SendMail(addr, auth, from, []string{to}, []byte(msg)); err != nil {
			log.Printf("mail %q: %v", subject, err)
		}
	}()
}
