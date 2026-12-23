package model

import "time"

// EnrollmentStatus = siklus pendaftaran satu akun ke sebuah poksi.
//
//	pending  — daftar tanpa kode undangan, menunggu Lembaga Kolaborasi menautkannya ke poksi
//	approved — akun sudah tertaut ke poksi dan boleh mengisi formulir poksi itu
type EnrollmentStatus string

const (
	EnrollmentPending  EnrollmentStatus = "pending"
	EnrollmentApproved EnrollmentStatus = "approved"
)

func IsValidEnrollmentStatus(s string) bool {
	switch EnrollmentStatus(s) {
	case EnrollmentPending, EnrollmentApproved:
		return true
	}
	return false
}

// Enrollment = pendaftaran satu akun ke satu poksi. user_id unik: satu akun satu poksi;
// satu poksi boleh punya beberapa akun pengurus yang mengisi formulir yang sama.
type Enrollment struct {
	ID             string           `bson:"_id" json:"id"`
	UserID         string           `bson:"user_id" json:"user_id"`
	PoksiID        string           `bson:"poksi_id,omitempty" json:"poksi_id,omitempty"`
	Status         EnrollmentStatus `bson:"status" json:"status"`
	EnrolledAt     time.Time        `bson:"enrolled_at" json:"enrolled_at"`
	ApprovedAt     *time.Time       `bson:"approved_at,omitempty" json:"approved_at,omitempty"`
	ApprovedBy     string           `bson:"approved_by,omitempty" json:"approved_by,omitempty"`
	UsedInviteCode string           `bson:"used_invite_code,omitempty" json:"used_invite_code,omitempty"`
	InviteCodeID   string           `bson:"invite_code_id,omitempty" json:"invite_code_id,omitempty"`
	UpdatedAt      time.Time        `bson:"updated_at" json:"updated_at"`
}

// HasAccess: sudah disetujui dan tertaut ke poksi.
func (e *Enrollment) HasAccess() bool {
	return e.Status == EnrollmentApproved && e.PoksiID != ""
}

// EnrollRequest = badan POST /api/enroll.
type EnrollRequest struct {
	InviteCode string `json:"invite_code,omitempty"`
}
