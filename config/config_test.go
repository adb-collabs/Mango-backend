package config

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func setAll(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{"MONGOSTRING", "MONGODB_NAME", "PASETO_PRIVATE_KEY", "PASETO_PUBLIC_KEY", "TOKEN_EXPIRY_HOURS",
		"ALLOWED_ORIGINS", "FRONTEND_BASE_URL", "MAIL_SENDER_EMAIL", "MAIL_SENDER_NAME", "GOOGLE_CLIENT_ID", "BREVO_API_KEY", "PORT"} {
		t.Setenv(k, "")
	}
	for k, v := range kv {
		t.Setenv(k, v)
	}
	SetEnv()
}

func lengkap() map[string]string {
	return map[string]string{
		"MONGOSTRING": "mongodb://x", "PASETO_PRIVATE_KEY": "a", "PASETO_PUBLIC_KEY": "b",
		"ALLOWED_ORIGINS": "https://a.test", "FRONTEND_BASE_URL": "https://a.test",
		"MAIL_SENDER_EMAIL": "n@a.test", "MAIL_SENDER_NAME": "N",
	}
}

func TestValidate_MenyebutSemuaYangKosong(t *testing.T) {
	setAll(t, nil)
	err := Validate()
	if err == nil {
		t.Fatal("env kosong harus ditolak")
	}
	for _, name := range []string{"MONGOSTRING", "PASETO_PRIVATE_KEY", "PASETO_PUBLIC_KEY", "FRONTEND_BASE_URL", "MAIL_SENDER_EMAIL", "MAIL_SENDER_NAME", "ALLOWED_ORIGINS"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("galat tidak menyebut %s: %v", name, err)
		}
	}
	setAll(t, lengkap())
	if err := Validate(); err != nil {
		t.Errorf("env lengkap harus lolos: %v", err)
	}
}

func TestValidate_AllowedOriginsTanpaPath(t *testing.T) {
	good := []string{"https://adb-collabs.github.io", "http://localhost:5173", "https://a.test/, http://127.0.0.1:5173"}
	for _, o := range good {
		kv := lengkap()
		kv["ALLOWED_ORIGINS"] = o
		setAll(t, kv)
		if err := Validate(); err != nil {
			t.Errorf("%q seharusnya sah: %v", o, err)
		}
	}
	bad := []string{
		"https://adb-collabs.github.io/Mango-frontend", // URL situs proyek lengkap: tak pernah cocok dengan header Origin
		"adb-collabs.github.io", "ftp://a.test", "https://a.test?x=1", "https://user@a.test", "https://ok.test,https://x.test/path",
	}
	for _, o := range bad {
		kv := lengkap()
		kv["ALLOWED_ORIGINS"] = o
		setAll(t, kv)
		err := Validate()
		if err == nil {
			t.Errorf("%q seharusnya ditolak", o)
		} else if !strings.Contains(err.Error(), "ALLOWED_ORIGINS") {
			t.Errorf("galat tidak menyebut ALLOWED_ORIGINS: %v", err)
		}
	}
}

func TestFrontendBaseURL_BolehBerisiPathSitusProyek(t *testing.T) {
	kv := lengkap()
	kv["FRONTEND_BASE_URL"] = "https://adb-collabs.github.io/Mango-frontend/"
	setAll(t, kv)
	if FrontendBaseURL != "https://adb-collabs.github.io/Mango-frontend" {
		t.Errorf("garis miring akhir dibuang, path dipertahankan: %q", FrontendBaseURL)
	}
	if err := Validate(); err != nil {
		t.Errorf("FRONTEND_BASE_URL dengan path sah: %v", err)
	}
}

func TestTidakAdaNilaiBawaanUntukPengirimDanFrontend(t *testing.T) {
	setAll(t, nil)
	if MailSenderEmail != "" || MailSenderName != "" || FrontendBaseURL != "" {
		t.Errorf("tidak boleh ada bawaan: %q %q %q", MailSenderEmail, MailSenderName, FrontendBaseURL)
	}
}

func TestSetEnv_NilaiBawaanDanNormalisasi(t *testing.T) {
	kv := lengkap()
	kv["TOKEN_EXPIRY_HOURS"] = "abc"
	kv["ALLOWED_ORIGINS"] = " https://a.test/ , https://B.test ,, "
	kv["FRONTEND_BASE_URL"] = "https://a.test///"
	setAll(t, kv)
	if TokenExpiry != 168*time.Hour {
		t.Errorf("TOKEN_EXPIRY_HOURS tak valid harus kembali ke 168 jam: %v", TokenExpiry)
	}
	if MongoDBName != "mango" || Port != "8080" {
		t.Errorf("bawaan: %q %q", MongoDBName, Port)
	}
	if len(AllowedOrigins) != 2 || AllowedOrigins[0] != "https://a.test" || AllowedOrigins[1] != "https://B.test" {
		t.Errorf("ALLOWED_ORIGINS: %q", AllowedOrigins)
	}
	if FrontendBaseURL != "https://a.test" {
		t.Errorf("FRONTEND_BASE_URL harus tanpa garis miring akhir: %q", FrontendBaseURL)
	}
	kv["TOKEN_EXPIRY_HOURS"] = "-5"
	setAll(t, kv)
	if TokenExpiry != 168*time.Hour {
		t.Errorf("nilai negatif harus ditolak: %v", TokenExpiry)
	}
}

func TestCORS(t *testing.T) {
	setAll(t, lengkap())
	h := func(origin, method string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/x", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		if SetAccessControlHeaders(w, r) != (method == http.MethodOptions) {
			t.Errorf("hanya preflight yang dijawab di sini (%s)", method)
		}
		return w
	}
	if got := h("https://A.TEST/", "GET").Header().Get("Access-Control-Allow-Origin"); got != "https://A.TEST/" {
		t.Errorf("origin sah (tak peka huruf, garis miring akhir) harus dipantulkan apa adanya: %q", got)
	}
	if got := h("https://jahat.test", "GET").Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("origin asing: %q", got)
	}
	if got := h("", "OPTIONS").Code; got != http.StatusNoContent {
		t.Errorf("preflight: %d", got)
	}
	if v := h("https://a.test", "GET").Header().Values("Vary"); len(v) == 0 {
		t.Error("harus ada Vary: Origin")
	}
}
