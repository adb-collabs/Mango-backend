package helper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"crlpoksi.local/gocroot/config"
)

func TestURLParam(t *testing.T) {
	cases := []struct {
		path, pattern string
		want          bool
	}{
		{"/modul/fase-1", "/modul/:slug", true},
		{"/modul/fase-1/complete", "/modul/:slug/complete", true},
		{"/modul/fase-1/complete", "/modul/:slug", false},
		{"/modul/", "/modul/:slug", false}, // slot kosong tidak cocok
		{"/modul", "/modul/:slug", false},
		{"/admin/users/abc/toggle-active", "/admin/users/:id/toggle-active", true},
		{"/admin/users/abc/toggle-active", "/admin/users/:id/change-role", false},
	}
	for _, c := range cases {
		if got := URLParam(c.path, c.pattern); got != c.want {
			t.Errorf("URLParam(%q,%q)=%v", c.path, c.pattern, got)
		}
	}
	if v := URLParamValue("/modul/fase-1/complete", "/modul/:slug/complete", "slug"); v != "fase-1" {
		t.Errorf("URLParamValue=%q", v)
	}
	if v := URLParamValue("/x", "/modul/:slug", "slug"); v != "" {
		t.Errorf("URLParamValue tak cocok seharusnya kosong: %q", v)
	}
}

func TestBearerToken(t *testing.T) {
	mk := func(h string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		if h != "" {
			r.Header.Set("Authorization", h)
		}
		return r
	}
	if g := BearerToken(mk("Bearer abc")); g != "abc" {
		t.Errorf("got %q", g)
	}
	if g := BearerToken(mk("bearer abc")); g != "abc" {
		t.Errorf("skema tak peka huruf: %q", g)
	}
	for _, h := range []string{"", "abc", "Basic abc", "Bearer ", "Bearer"} {
		if g := BearerToken(mk(h)); g != "" {
			t.Errorf("%q seharusnya kosong, dapat %q", h, g)
		}
	}
	// Header Token dan Login (milik SLR) tidak lagi dipakai.
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Token", "abc")
	r.Header.Set("Login", "abc")
	if g := BearerToken(r); g != "" {
		t.Errorf("Token/Login tidak boleh dipakai: %q", g)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:5555"
	if g := ClientIP(r); g != "192.0.2.1" {
		t.Errorf("RemoteAddr: %q", g)
	}
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if g := ClientIP(r); g != "203.0.113.9" {
		t.Errorf("XFF memakai entri paling kanan: %q", g)
	}
}

func TestPageParams(t *testing.T) {
	p := ReadPageParams(map[string][]string{"page": {"3"}, "limit": {"500"}})
	if p.Page != 3 || p.Limit != MaxPageSize || p.Skip() != int64(2*MaxPageSize) {
		t.Errorf("%+v skip=%d", p, p.Skip())
	}
	d := ReadPageParams(nil)
	if d.Page != 1 || d.Limit != DefaultPageSize {
		t.Errorf("bawaan: %+v", d)
	}
	if n := (PageParams{Page: 1, Limit: 50}).TotalPages(101); n != 3 {
		t.Errorf("TotalPages=%d", n)
	}
}

// ── PASETO ──────────────────────────────────────────────────

func setKeys(t *testing.T) paseto.V4AsymmetricSecretKey {
	t.Helper()
	sk := paseto.NewV4AsymmetricSecretKey()
	config.PrivateKey, config.PublicKey = sk.ExportHex(), sk.Public().ExportHex()
	config.TokenExpiry = time.Hour
	return sk
}

func TestToken_RoundTrip(t *testing.T) {
	setKeys(t)
	tok, err := EncodeToken("user-1", "sesi-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tok, "v4.public.") {
		t.Errorf("seharusnya v4.public: %.12s", tok)
	}
	c, err := DecodeToken(tok)
	if err != nil || c.UserID != "user-1" || c.SessionID != "sesi-1" {
		t.Fatalf("claims=%+v err=%v", c, err)
	}
	if d := time.Since(c.IssuedAt); d < -time.Minute || d > time.Minute {
		t.Errorf("iat tidak wajar: %v", c.IssuedAt)
	}
}

func TestToken_Expired(t *testing.T) {
	setKeys(t)
	tok, _ := encodeTokenAt("u", "s", time.Now().UTC().Add(-2*time.Hour)) // exp = 1 jam lalu
	if _, err := DecodeToken(tok); err == nil {
		t.Fatal("token kedaluwarsa harus ditolak")
	}
}

func TestToken_NotYetValid(t *testing.T) {
	setKeys(t)
	tok, _ := encodeTokenAt("u", "s", time.Now().UTC().Add(10*time.Minute)) // nbf = 9 menit lagi
	if _, err := DecodeToken(tok); err == nil {
		t.Fatal("token yang belum berlaku (nbf) harus ditolak")
	}
}

func TestToken_ToleransiSelisihJam(t *testing.T) {
	setKeys(t)
	// Diterbitkan instance yang jamnya 30 detik lebih maju: nbf = iat - 1 menit, tetap sah.
	tok, _ := encodeTokenAt("u", "s", time.Now().UTC().Add(30*time.Second))
	if _, err := DecodeToken(tok); err != nil {
		t.Fatalf("selisih jam 30 detik harus ditoleransi: %v", err)
	}
}

func TestToken_AudienceSalah(t *testing.T) {
	sk := setKeys(t)
	tk := paseto.NewToken()
	tk.SetSubject("u")
	tk.SetAudience("aplikasi-lain")
	tk.SetIssuedAt(time.Now())
	tk.SetNotBefore(time.Now().Add(-time.Minute))
	tk.SetExpiration(time.Now().Add(time.Hour))
	if _, err := DecodeToken(tk.V4Sign(sk, nil)); err == nil {
		t.Fatal("aud salah harus ditolak")
	}
	tk2 := paseto.NewToken() // tanpa aud sama sekali
	tk2.SetSubject("u")
	tk2.SetIssuedAt(time.Now())
	tk2.SetNotBefore(time.Now().Add(-time.Minute))
	tk2.SetExpiration(time.Now().Add(time.Hour))
	if _, err := DecodeToken(tk2.V4Sign(sk, nil)); err == nil {
		t.Fatal("token tanpa aud harus ditolak")
	}
}

func TestToken_Diubah(t *testing.T) {
	setKeys(t)
	tok, _ := EncodeToken("u", "s")
	b := []byte(tok)
	i := len(b) / 2
	if b[i] == 'A' {
		b[i] = 'B'
	} else {
		b[i] = 'A'
	}
	if _, err := DecodeToken(string(b)); err == nil {
		t.Fatal("token yang diubah satu karakter harus ditolak")
	}
}

func TestToken_KunciLain(t *testing.T) {
	setKeys(t)
	tok, _ := EncodeToken("u", "s")
	setKeys(t) // pasangan kunci baru: tanda tangan lama tak lagi sah
	if _, err := DecodeToken(tok); err == nil {
		t.Fatal("token bertanda tangan kunci lain harus ditolak")
	}
}

func TestToken_BukanV4DanKosong(t *testing.T) {
	setKeys(t)
	for _, s := range []string{"", "abc", "v4.public.", "v4.local.xyz", "eyJhbGciOiJub25lIn0.e30."} {
		if _, err := DecodeToken(s); err == nil {
			t.Errorf("%q harus ditolak", s)
		}
	}
}

func TestToken_KunciTidakDiisi(t *testing.T) {
	config.PrivateKey, config.PublicKey = "", ""
	if _, err := EncodeToken("u", "s"); err == nil {
		t.Error("EncodeToken tanpa kunci harus galat")
	}
	if _, err := DecodeToken("v4.public.x"); err == nil {
		t.Error("DecodeToken tanpa kunci harus galat")
	}
	config.PrivateKey, config.PublicKey = "bukan-hex", "bukan-hex"
	if _, err := EncodeToken("u", "s"); err == nil {
		t.Error("kunci tak valid harus galat")
	}
}

// Token wajib terikat pada sesi: tanpa jti tidak diterbitkan dan tidak diterima
// (token yang terbit sebelum sesi dicatat di server ikut tertolak).
func TestToken_TanpaSesi(t *testing.T) {
	sk := setKeys(t)
	if _, err := EncodeToken("u", ""); err == nil {
		t.Error("EncodeToken tanpa sesi harus galat")
	}
	now := time.Now().UTC()
	tk := paseto.NewToken()
	tk.SetSubject("u")
	tk.SetAudience(config.TokenAudience)
	tk.SetIssuedAt(now)
	tk.SetNotBefore(now.Add(-time.Minute))
	tk.SetExpiration(now.Add(time.Hour))
	if _, err := DecodeToken(tk.V4Sign(sk, nil)); err == nil {
		t.Error("token tanpa jti harus ditolak")
	}
}
