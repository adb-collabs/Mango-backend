package helper

import (
	"errors"
	"strings"

	"crlpoksi.local/gocroot/model"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrAdminExists     = errors.New("akun dengan email itu sudah ada (pakai promote untuk menjadikannya superadmin)")
	ErrAdminNotCreated = errors.New("tidak ada perubahan")
)

// SeedAdmin membuat akun superadmin pertama (tidak ada jalur API untuk itu: pendaftaran
// dan Google SSO selalu membuat role user, dan mengubah role butuh superadmin).
// promote=true menaikkan akun yang sudah ada menjadi superadmin (dan mengaktifkannya).
// created=false dan err=nil berarti akun itu memang sudah superadmin aktif.
func SeedAdmin(email, name, password string, promote bool) (created bool, err error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if email == "" || len(password) < 8 || len(password) > 72 {
		return false, errors.New("email wajib diisi dan kata sandi harus 8-72 karakter")
	}
	existing, err := GetOneDoc[model.User](model.CollUsers, bson.M{"email": email})
	switch {
	case err == nil:
		if existing.Role == model.RoleSuperadmin && existing.IsActive {
			return false, nil
		}
		if !promote {
			return false, ErrAdminExists
		}
		return false, UpdateOneDoc(model.CollUsers, bson.M{"_id": existing.ID},
			bson.M{"role": model.RoleSuperadmin, "is_active": true, "updated_at": Now().UTC()})
	case !errors.Is(err, ErrNoDocument):
		return false, err
	}
	if len([]rune(name)) < 2 {
		name = "Administrator"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return false, err
	}
	t := Now().UTC()
	return true, InsertOneDoc(model.CollUsers, model.User{
		ID: uuid.NewString(), Name: name, Email: email, PasswordHash: string(hash),
		Affiliation: "Administrator", Role: model.RoleSuperadmin, IsActive: true, CreatedAt: t, UpdatedAt: t,
	})
}
