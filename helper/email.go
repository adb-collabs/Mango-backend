package helper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"crlpoksi.local/gocroot/config"
)

// Email transaksional lewat API HTTPS Brevo (Cloud Run memblokir port 25).
// Dokumentasi: https://developers.brevo.com/reference/sendtransacemail
// Sukses = status 2xx. Bentuk permintaan sama dengan rujukan SLR.

const brevoSendURL = "https://api.brevo.com/v3/smtp/email"

// ErrMailDisabled = BREVO_API_KEY kosong, email tidak dikirim.
var ErrMailDisabled = errors.New("BREVO_API_KEY belum diisi; email tidak dikirim")

// Mailer memungkinkan pengiriman email diganti di uji.
type Mailer interface {
	Send(toEmail, toName, subject, htmlBody string) error
}

// DefaultMailer dipakai controller; uji mengganti nilainya.
var DefaultMailer Mailer = brevoMailer{}

var emailHTTPClient = &http.Client{Timeout: 10 * time.Second}

type brevoMailer struct{}

func (brevoMailer) Send(toEmail, toName, subject, htmlBody string) error {
	if config.BrevoAPIKey == "" {
		return ErrMailDisabled
	}
	payload := map[string]any{
		"sender":      map[string]string{"name": config.MailSenderName, "email": config.MailSenderEmail},
		"to":          []map[string]string{{"email": toEmail, "name": toName}},
		"subject":     subject,
		"htmlContent": htmlBody,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("susun email: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, brevoSendURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("susun permintaan: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("api-key", config.BrevoAPIKey)

	res, err := emailHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("kirim ke Brevo: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("Brevo status %d: %s", res.StatusCode, string(errBody))
	}
	return nil
}
