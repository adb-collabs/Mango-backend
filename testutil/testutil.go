// Package testutil menyiapkan lingkungan uji integrasi: MongoDB uji dengan
// database unik per tes, kunci PASETO baru, dan penangkap email. Uji dilewati
// bila MongoDB tidak terjangkau, kecuali REQUIRE_MONGO diisi (dipakai CI).
//
//	mongod --dbpath <folder sementara> --port 27018
//	go test ./...                                   # bawaan: mongodb://localhost:27018
//	TEST_MONGOSTRING=mongodb://... REQUIRE_MONGO=1 go test ./...
package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"aidanwoods.dev/go-paseto"
	"crlpoksi.local/gocroot/config"
	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"crlpoksi.local/gocroot/route"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const TestOrigin = "https://app.example.test"

type Mail struct{ To, Subject, Body string }

// Mailer menangkap email alih-alih mengirim.
type Mailer struct {
	mu   sync.Mutex
	Sent []Mail
	Fail error
}

func (m *Mailer) Send(to, name, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Sent = append(m.Sent, Mail{to, subject, body})
	return m.Fail
}

func (m *Mailer) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.Sent)
}

var tokenRe = regexp.MustCompile(`/reset-password/\?token=([0-9a-f]+)`)

// LastResetToken mengambil token dari tautan di email terakhir.
func (m *Mailer) LastResetToken() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Sent) == 0 {
		return ""
	}
	if g := tokenRe.FindStringSubmatch(m.Sent[len(m.Sent)-1].Body); g != nil {
		return g[1]
	}
	return ""
}

type Env struct {
	T      *testing.T
	DB     *mongo.Database
	Mailer *Mailer
}

func mongoURI() string {
	if u := os.Getenv("TEST_MONGOSTRING"); u != "" {
		return u
	}
	return "mongodb://localhost:27018"
}

// Setup menyiapkan config, koneksi (lewat helper.DB sungguhan, jadi pembuatan
// indeks ikut teruji), dan pembersihan.
func Setup(t *testing.T) *Env {
	t.Helper()
	uri := mongoURI()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	probe, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(2*time.Second))
	if err == nil {
		err = probe.Ping(ctx, nil)
		_ = probe.Disconnect(context.Background())
	}
	if err != nil {
		if os.Getenv("REQUIRE_MONGO") != "" {
			t.Fatalf("MongoDB uji tidak terjangkau di %s: %v", uri, err)
		}
		t.Skipf("MongoDB uji tidak terjangkau di %s (jalankan: mongod --dbpath <folder sementara> --port 27018): %v", uri, err)
	}

	sk := paseto.NewV4AsymmetricSecretKey()
	config.MongoString = uri
	config.MongoDBName = "pdk_test_" + uuid.NewString()[:8]
	config.PrivateKey, config.PublicKey = sk.ExportHex(), sk.Public().ExportHex()
	config.TokenExpiry = 24 * time.Hour
	config.GoogleClientID = ""
	config.BrevoAPIKey = ""
	config.MailSenderEmail, config.MailSenderName = "noreply@example.test", "Mango Uji"
	config.FrontendBaseURL = TestOrigin
	config.AllowedOrigins = []string{TestOrigin}
	helper.Now = time.Now
	helper.ResetDB()

	d, err := helper.DB()
	if err != nil {
		t.Fatalf("helper.DB: %v", err)
	}
	mailer := &Mailer{}
	helper.DefaultMailer = mailer
	t.Cleanup(func() {
		_ = d.Drop(context.Background())
		helper.CloseDB(context.Background())
		helper.ResetDB()
		helper.Now = time.Now
	})
	return &Env{T: t, DB: d, Mailer: mailer}
}

type Resp struct {
	Code   int
	Header http.Header
	Body   []byte
}

func (r Resp) Map() map[string]any {
	var m map[string]any
	_ = json.Unmarshal(r.Body, &m)
	return m
}

func (r Resp) Str(key string) string { s, _ := r.Map()[key].(string); return s }

// Do menjalankan satu permintaan lewat route.URL (tanpa jaringan).
func (e *Env) Do(method, path string, body any, token string, headers ...string) Resp {
	e.T.Helper()
	var rd *bytes.Reader
	switch b := body.(type) {
	case nil:
		rd = bytes.NewReader(nil)
	case string:
		rd = bytes.NewReader([]byte(b))
	default:
		j, err := json.Marshal(b)
		if err != nil {
			e.T.Fatal(err)
		}
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	route.URL(rec, req)
	return Resp{Code: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

var seq int
var seqMu sync.Mutex

func uniq() int {
	seqMu.Lock()
	defer seqMu.Unlock()
	seq++
	return seq
}

// Email membuat email unik untuk uji.
func Email(prefix string) string {
	return prefix + "-" + uuid.NewString()[:6] + "@example.test"
}

const Password = "kata-sandi-uji-123"

// Register mendaftarkan user dan mengembalikan token dan ID.
func (e *Env) Register(email, code string) (token, userID string, resp Resp) {
	e.T.Helper()
	body := map[string]any{"name": "Peserta Uji", "email": email, "password": Password, "affiliation": "Universitas Uji"}
	if code != "" {
		body["invite_code"] = code
	}
	resp = e.Do("POST", "/register", body, "", "X-Forwarded-For", "10.0.0."+strconv.Itoa(uniq()%250+1))
	m := resp.Map()
	token, _ = m["token"].(string)
	if u, ok := m["user"].(map[string]any); ok {
		userID, _ = u["id"].(string)
	}
	return
}

func (e *Env) Login(email, password string) Resp {
	e.T.Helper()
	return e.Do("POST", "/login", map[string]string{"email": email, "password": password}, "", "X-Forwarded-For", "10.1.0."+strconv.Itoa(uniq()%250+1))
}

// MakeAdmin mendaftarkan user lalu menaikkannya menjadi superadmin langsung di DB
// (tak ada jalur API untuk superadmin pertama; lihat tools/seed-admin).
func (e *Env) MakeAdmin() (token, userID string) {
	e.T.Helper()
	return e.makeStaf(model.RoleSuperadmin)
}

// MakeDirACC mendaftarkan user lalu menjadikannya Dir ACC langsung di DB.
func (e *Env) MakeDirACC() (token, userID string) {
	e.T.Helper()
	return e.makeStaf(model.RoleDirACC)
}

func (e *Env) makeStaf(role string) (token, userID string) {
	e.T.Helper()
	email := Email(role)
	_, id, resp := e.Register(email, "")
	if resp.Code != http.StatusCreated {
		e.T.Fatalf("daftar %s: %d %s", role, resp.Code, resp.Body)
	}
	if _, err := e.DB.Collection(model.CollUsers).UpdateOne(context.Background(), bson.M{"_id": id}, bson.M{"$set": bson.M{"role": role}}); err != nil {
		e.T.Fatal(err)
	}
	l := e.Login(email, Password)
	tok, _ := l.Map()["token"].(string)
	return tok, id
}

// DeleteEnrollment menghapus pendaftaran user, untuk menguji akun yang punya
// akun tetapi belum terdaftar (mis. hasil tools/seed-admin).
func (e *Env) DeleteEnrollment(userID string) {
	e.T.Helper()
	if _, err := e.DB.Collection(model.CollEnrollments).DeleteMany(context.Background(), bson.M{"user_id": userID}); err != nil {
		e.T.Fatal(err)
	}
}

// MakePoksi membuat poksi bernama unik lewat API admin dan mengembalikan ID-nya.
func (e *Env) MakePoksi(adminToken string) string {
	e.T.Helper()
	r := e.Do("POST", "/admin/poksi", map[string]string{"nama": "Poksi Uji " + uuid.NewString()[:6]}, adminToken)
	if r.Code != http.StatusCreated {
		e.T.Fatalf("buat poksi: %d %s", r.Code, r.Body)
	}
	p, _ := r.Map()["poksi"].(map[string]any)
	id, _ := p["id"].(string)
	return id
}

// Approve menyetujui pendaftaran user dan menautkannya ke poksi langsung di DB.
func (e *Env) Approve(userID, poksiID string) {
	e.T.Helper()
	_, err := e.DB.Collection(model.CollEnrollments).UpdateOne(context.Background(),
		bson.M{"user_id": userID},
		bson.M{"$set": bson.M{"status": "approved", "poksi_id": poksiID}})
	if err != nil {
		e.T.Fatal(err)
	}
}
