// Package model berisi struct data (bertag BSON untuk MongoDB, JSON untuk respons).
package model

import "time"

// Nama koleksi MongoDB.
const (
	CollUsers        = "users"
	CollEnrollments  = "enrollments"
	CollInviteCodes  = "invite_codes"
	CollResetTokens  = "password_reset_tokens"
	CollAuthThrottle = "auth_throttle"
)

// Peran akun. Pengurus Pusat Riset mengisi formulir; Dir ACC membaca panel CRL dan memberi masukan;
// Superadmin memegang seluruh panel ACC (akun, peran, kode undangan, penautan, Pusat Riset).
const (
	RoleUser       = "user"
	RoleDirACC     = "diracc"
	RoleSuperadmin = "superadmin"
)

// RoleSah: peran yang dapat diberikan lewat panel ACC.
func RoleSah(r string) bool { return r == RoleUser || r == RoleDirACC || r == RoleSuperadmin }

// RoleStaf: peran yang membuka panel ACC.
func RoleStaf(r string) bool { return r == RoleDirACC || r == RoleSuperadmin }

// User = akun pengurus Pusat Riset atau staf ACC. _id berupa UUID string.
type User struct {
	ID           string `bson:"_id" json:"id"`
	Name         string `bson:"name" json:"name"`
	Email        string `bson:"email" json:"email"`
	PasswordHash string `bson:"password_hash,omitempty" json:"-"`
	Affiliation  string `bson:"affiliation,omitempty" json:"affiliation,omitempty"`
	Role         string `bson:"role" json:"role"`
	IsActive     bool   `bson:"is_active" json:"is_active"`
	GoogleSub    string `bson:"google_sub,omitempty" json:"-"`

	// TokensValidAfter: token dengan iat lebih awal ditolak. Dinaikkan saat
	// kata sandi direset, akun dinonaktifkan, atau admin mengeluarkan akun
	// dari semua perangkat.
	TokensValidAfter time.Time `bson:"tokens_valid_after" json:"-"`

	// SessionsEvicted: berapa kali sesi yang masih berlaku dikeluarkan karena
	// akun masuk di perangkat melebihi batas. Hanya tampil di panel admin.
	SessionsEvicted int        `bson:"sessions_evicted,omitempty" json:"-"`
	LastEvictedAt   *time.Time `bson:"last_evicted_at,omitempty" json:"-"`

	CreatedAt time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time `bson:"updated_at" json:"updated_at"`
}

// Cara login yang tersedia untuk sebuah akun (untuk panel admin).
const (
	AuthPassword = "password"
	AuthGoogle   = "google"
)

func (u *User) AuthMethods() []string {
	m := []string{}
	if u.PasswordHash != "" {
		m = append(m, AuthPassword)
	}
	if u.GoogleSub != "" {
		m = append(m, AuthGoogle)
	}
	return m
}

// RegisterRequest = badan POST /register. InviteCode opsional: kode valid menautkan akun
// langsung ke poksi pemilik kode; tanpa kode berstatus pending.
type RegisterRequest struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	Affiliation string `json:"affiliation"`
	InviteCode  string `json:"invite_code,omitempty"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResponse = respons standar login, register, dan SSO.
type AuthResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Token    string `json:"token,omitempty"`
	Redirect string `json:"redirect,omitempty"`
	User     *User  `json:"user,omitempty"`
}

// PasswordResetToken = token reset sekali pakai; yang disimpan hanya hash SHA-256.
type PasswordResetToken struct {
	ID        string    `bson:"_id" json:"-"`
	UserID    string    `bson:"user_id" json:"-"`
	TokenHash string    `bson:"token_hash" json:"-"`
	CreatedAt time.Time `bson:"created_at" json:"-"`
	ExpiresAt time.Time `bson:"expires_at" json:"-"`
}
