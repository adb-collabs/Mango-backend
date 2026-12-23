package model

import "time"

const CollSessions = "sessions"

// Session = satu login di satu perangkat. _id (UUID) tertanam di token sebagai
// klaim jti; token tanpa sesi yang masih ada ditolak (lihat helper.RequireAuth).
//
// IP dan UserAgent hanya keterangan untuk admin, tidak dipakai untuk memutuskan
// boleh tidaknya masuk (peserta di satu wifi berbagi IP yang sama).
type Session struct {
	ID         string    `bson:"_id" json:"id"`
	UserID     string    `bson:"user_id" json:"-"`
	CreatedAt  time.Time `bson:"created_at" json:"created_at"`
	LastSeenAt time.Time `bson:"last_seen_at" json:"last_seen_at"`
	ExpiresAt  time.Time `bson:"expires_at" json:"expires_at"`
	IP         string    `bson:"ip,omitempty" json:"ip,omitempty"`
	UserAgent  string    `bson:"user_agent,omitempty" json:"user_agent,omitempty"`
}
