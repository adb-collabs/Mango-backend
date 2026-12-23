package helper

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"

	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrInviteInvalid   = errors.New("kode undangan tidak valid")
	ErrAlreadyEnrolled = errors.New("sudah terdaftar")
)

func GetUserEnrollment(userID string) (model.Enrollment, error) {
	return GetOneDoc[model.Enrollment](model.CollEnrollments, bson.M{"user_id": userID})
}

func ListUserEnrollments(userID string) ([]model.Enrollment, error) {
	return GetAllDocs[model.Enrollment](model.CollEnrollments, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "enrolled_at", Value: 1}}))
}

// RedeemInviteCode menebus satu pemakaian kode secara atomik: syarat aktif,
// belum kedaluwarsa, dan kuota belum habis dicek dalam filter yang sama dengan
// kenaikan used_count, jadi dua pendaftar bersamaan tidak bisa melewati kuota
// (SLR memakai $inc tanpa syarat setelah enrollment dibuat).
func RedeemInviteCode(rawCode string) (model.InviteCode, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	now := Now().UTC()
	filter := bson.M{
		"code":      code,
		"is_active": true,
		"$and": bson.A{
			bson.M{"$or": bson.A{
				bson.M{"expires_at": bson.M{"$exists": false}},
				bson.M{"expires_at": bson.M{"$gt": now}},
			}},
			bson.M{"$or": bson.A{
				bson.M{"max_uses": bson.M{"$lte": 0}},
				bson.M{"$expr": bson.M{"$lt": bson.A{"$used_count", "$max_uses"}}},
			}},
		},
	}
	ic, err := FindOneAndUpdateDoc[model.InviteCode](model.CollInviteCodes, filter,
		bson.M{"$inc": bson.M{"used_count": 1}})
	if err == nil {
		return ic, nil
	}
	if !errors.Is(err, ErrNoDocument) {
		return model.InviteCode{}, err
	}
	return model.InviteCode{}, ErrInviteInvalid
}

// ReleaseInviteCode mengembalikan satu pemakaian (kompensasi bila pendaftaran gagal sesudah penebusan).
func ReleaseInviteCode(id string) {
	_, _ = UpdateOneRaw(model.CollInviteCodes,
		bson.M{"_id": id, "used_count": bson.M{"$gt": 0}},
		bson.M{"$inc": bson.M{"used_count": -1}})
}

type EnrollmentInput struct {
	UserID string
	Code   *model.InviteCode // nil = pending; ada = langsung disetujui
}

// CreateEnrollment membuat enrollment: DISETUJUI dan tertaut ke poksi pemilik kode bila ada kode undangan yang sah,
// pending bila tidak. approved_by sengaja kosong (tidak ada admin yang bertindak saat itu); used_invite_code dan
// invite_code_id mencatat asalnya.
// ErrAlreadyEnrolled bila user itu sudah punya pendaftaran.
func CreateEnrollment(in EnrollmentInput) (model.Enrollment, error) {
	now := Now().UTC()
	e := model.Enrollment{
		ID: uuid.NewString(), UserID: in.UserID,
		Status: model.EnrollmentPending, EnrolledAt: now, UpdatedAt: now,
	}
	if in.Code != nil {
		e.Status = model.EnrollmentApproved
		e.PoksiID = in.Code.PoksiID
		e.ApprovedAt = &now
		e.UsedInviteCode = in.Code.Code
		e.InviteCodeID = in.Code.ID
	}
	if err := InsertOneDoc(model.CollEnrollments, e); err != nil {
		if IsDuplicateKey(err) {
			return model.Enrollment{}, ErrAlreadyEnrolled
		}
		return model.Enrollment{}, err
	}
	return e, nil
}

// kode undangan: 8 huruf besar dan angka tanpa karakter yang membingungkan (0 O 1 I L).
const inviteAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func GenerateInviteCodeString() (string, error) {
	out := make([]byte, 8)
	max := big.NewInt(int64(len(inviteAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = inviteAlphabet[n.Int64()]
	}
	return string(out), nil
}
