package model

import "time"

// InviteCode = kode undangan buatan Lembaga Kolaborasi untuk satu poksi; pendaftar yang memakainya
// langsung tertaut ke poksi itu tanpa menunggu persetujuan.
type InviteCode struct {
	ID        string     `bson:"_id" json:"id"`
	Code      string     `bson:"code" json:"code"`
	PoksiID   string     `bson:"poksi_id" json:"poksi_id"`
	Notes     string     `bson:"notes,omitempty" json:"notes,omitempty"`
	CreatedBy string     `bson:"created_by" json:"created_by"`
	CreatedAt time.Time  `bson:"created_at" json:"created_at"`
	ExpiresAt *time.Time `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	IsActive  bool       `bson:"is_active" json:"is_active"`
	MaxUses   int        `bson:"max_uses" json:"max_uses"` // 0 = tak terbatas
	UsedCount int        `bson:"used_count" json:"used_count"`
	UpdatedAt *time.Time `bson:"updated_at,omitempty" json:"updated_at,omitempty"`
	UpdatedBy string     `bson:"updated_by,omitempty" json:"updated_by,omitempty"`
}

// IsUsable: aktif, belum kedaluwarsa, dan kuota belum habis.
func (c *InviteCode) IsUsable(now time.Time) bool {
	if !c.IsActive {
		return false
	}
	if c.ExpiresAt != nil && !now.Before(*c.ExpiresAt) {
		return false
	}
	if c.MaxUses > 0 && c.UsedCount >= c.MaxUses {
		return false
	}
	return true
}

// Kondisi kode untuk panel admin; menjelaskan alasan, bukan sekadar ya atau tidak.
const (
	InviteStateActive    = "active"
	InviteStateDisabled  = "disabled"
	InviteStateExpired   = "expired"
	InviteStateExhausted = "exhausted"
)

func (c *InviteCode) State(now time.Time) string {
	switch {
	case !c.IsActive:
		return InviteStateDisabled
	case c.ExpiresAt != nil && !now.Before(*c.ExpiresAt):
		return InviteStateExpired
	case c.MaxUses > 0 && c.UsedCount >= c.MaxUses:
		return InviteStateExhausted
	}
	return InviteStateActive
}
