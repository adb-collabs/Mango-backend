// Package config menyimpan konfigurasi aplikasi yang dibaca dari env.
//
// Berbeda dari rujukan (SLR): alamat pengirim email dan URL frontend tidak
// punya nilai bawaan, dan Validate() menolak start bila variabel wajib kosong.
// Koneksi MongoDB tidak ada di sini; lihat helper/db.go (lazy, bisa diulang).
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// TokenAudience mengikat token ke aplikasi ini (klaim aud).
	TokenAudience = "mango"
)

var (
	MongoString string
	MongoDBName string

	// PrivateKey dan PublicKey = pasangan kunci PASETO V4 public (hex).
	PrivateKey string
	PublicKey  string

	TokenExpiry time.Duration
	Port        string

	// GoogleClientID kosong = Google SSO nonaktif.
	GoogleClientID string

	// BrevoAPIKey kosong = email tidak dikirim (permintaan reset tetap dijawab
	// generik; kegagalan hanya dicatat di log server).
	BrevoAPIKey     string
	MailSenderEmail string
	MailSenderName  string

	// FrontendBaseURL = alamat frontend tanpa garis miring akhir (untuk tautan di email).
	FrontendBaseURL string

	// AllowedOrigins = origin yang boleh memanggil API (CORS).
	AllowedOrigins []string
)

// SetEnv membaca env ke variabel global. Aman dipanggil berulang.
func SetEnv() {
	MongoString = getEnv("MONGOSTRING", "")
	MongoDBName = getEnv("MONGODB_NAME", "mango")

	PrivateKey = getEnv("PASETO_PRIVATE_KEY", "")
	PublicKey = getEnv("PASETO_PUBLIC_KEY", "")

	hours, err := strconv.Atoi(getEnv("TOKEN_EXPIRY_HOURS", "168"))
	if err != nil || hours <= 0 {
		hours = 168
	}
	TokenExpiry = time.Duration(hours) * time.Hour

	Port = getEnv("PORT", "8080")
	GoogleClientID = getEnv("GOOGLE_CLIENT_ID", "")

	BrevoAPIKey = getEnv("BREVO_API_KEY", "")
	MailSenderEmail = getEnv("MAIL_SENDER_EMAIL", "")
	MailSenderName = getEnv("MAIL_SENDER_NAME", "")
	FrontendBaseURL = strings.TrimRight(getEnv("FRONTEND_BASE_URL", ""), "/")

	AllowedOrigins = splitList(getEnv("ALLOWED_ORIGINS", ""))
}

// Validate mengembalikan galat yang menyebut semua variabel wajib yang kosong.
func Validate() error {
	var missing []string
	need := func(name, val string) {
		if strings.TrimSpace(val) == "" {
			missing = append(missing, name)
		}
	}
	need("MONGOSTRING", MongoString)
	need("PASETO_PRIVATE_KEY", PrivateKey)
	need("PASETO_PUBLIC_KEY", PublicKey)
	need("FRONTEND_BASE_URL", FrontendBaseURL)
	need("MAIL_SENDER_EMAIL", MailSenderEmail)
	need("MAIL_SENDER_NAME", MailSenderName)
	if len(AllowedOrigins) == 0 {
		missing = append(missing, "ALLOWED_ORIGINS")
	}
	if len(missing) > 0 {
		return fmt.Errorf("variabel env wajib belum diisi: %s", strings.Join(missing, ", "))
	}
	// Origin CORS tidak pernah memuat path. Di situs proyek GitHub Pages sangat mudah menempelkan
	// URL lengkap (https://org.github.io/repo); itu diam-diam tidak pernah cocok, jadi ditolak di sini.
	for _, o := range AllowedOrigins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return fmt.Errorf("ALLOWED_ORIGINS harus berisi origin (skema://host[:port], tanpa path): %q (alamat situs proyek seperti https://org.github.io/repo masuk FRONTEND_BASE_URL, bukan di sini)", o)
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimRight(strings.TrimSpace(p), "/")
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
