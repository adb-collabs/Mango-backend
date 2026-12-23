package helper

import (
	"errors"
	"sync"
	"time"

	"aidanwoods.dev/go-paseto"
	"crlpoksi.local/gocroot/config"
)

// Token = PASETO V4 public (Ed25519).
//
// Klaim: sub = ID user, jti = ID sesi (koleksi sessions), iat, nbf (= iat -
// tokenSkew, toleransi selisih jam antar-instance), exp (config.TokenExpiry),
// aud (config.TokenAudience). Footer kosong. Pencabutan dilakukan dengan
// menghapus sesinya, dan lewat is_active serta users.tokens_valid_after
// (lihat RequireAuth).
//
// Parser memakai NewParser (NotExpired sudah terpasang) + NotBeforeNbf +
// ForAudience; tanda tangan diperiksa oleh ParseV4Public.

const tokenSkew = time.Minute

// Claims = klaim yang dipakai aplikasi dari token yang sudah terverifikasi.
type Claims struct {
	UserID    string
	SessionID string
	IssuedAt  time.Time
}

var (
	keyMu    sync.Mutex
	cachedSK paseto.V4AsymmetricSecretKey
	cachedSH string
	cachedPK paseto.V4AsymmetricPublicKey
	cachedPH string
)

func secretKey() (paseto.V4AsymmetricSecretKey, error) {
	keyMu.Lock()
	defer keyMu.Unlock()
	if config.PrivateKey == "" {
		return paseto.V4AsymmetricSecretKey{}, errors.New("PASETO_PRIVATE_KEY belum diisi")
	}
	if cachedSH == config.PrivateKey {
		return cachedSK, nil
	}
	k, err := paseto.NewV4AsymmetricSecretKeyFromHex(config.PrivateKey)
	if err != nil {
		return paseto.V4AsymmetricSecretKey{}, errors.New("PASETO_PRIVATE_KEY tidak valid (hex kunci rahasia V4): " + err.Error())
	}
	cachedSK, cachedSH = k, config.PrivateKey
	return k, nil
}

func publicKey() (paseto.V4AsymmetricPublicKey, error) {
	keyMu.Lock()
	defer keyMu.Unlock()
	if config.PublicKey == "" {
		return paseto.V4AsymmetricPublicKey{}, errors.New("PASETO_PUBLIC_KEY belum diisi")
	}
	if cachedPH == config.PublicKey {
		return cachedPK, nil
	}
	k, err := paseto.NewV4AsymmetricPublicKeyFromHex(config.PublicKey)
	if err != nil {
		return paseto.V4AsymmetricPublicKey{}, errors.New("PASETO_PUBLIC_KEY tidak valid (hex kunci publik V4): " + err.Error())
	}
	cachedPK, cachedPH = k, config.PublicKey
	return k, nil
}

// EncodeToken menerbitkan token untuk userID yang terikat pada sesi sessionID.
func EncodeToken(userID, sessionID string) (string, error) {
	return encodeTokenAt(userID, sessionID, time.Now().UTC())
}

func encodeTokenAt(userID, sessionID string, now time.Time) (string, error) {
	if sessionID == "" {
		return "", errors.New("token harus terikat pada sesi")
	}
	sk, err := secretKey()
	if err != nil {
		return "", err
	}
	t := paseto.NewToken()
	t.SetSubject(userID)
	t.SetJti(sessionID)
	t.SetAudience(config.TokenAudience)
	t.SetIssuedAt(now)
	t.SetNotBefore(now.Add(-tokenSkew))
	t.SetExpiration(now.Add(config.TokenExpiry))
	return t.V4Sign(sk, nil), nil
}

// DecodeToken memverifikasi tanda tangan, kedaluwarsa, nbf, dan aud, lalu
// mengembalikan klaim yang dipakai aplikasi.
func DecodeToken(token string) (Claims, error) {
	if token == "" {
		return Claims{}, errors.New("token kosong")
	}
	pk, err := publicKey()
	if err != nil {
		return Claims{}, err
	}
	p := paseto.NewParser()
	p.AddRule(paseto.NotBeforeNbf(), paseto.ForAudience(config.TokenAudience))

	parsed, err := p.ParseV4Public(pk, token, nil)
	if err != nil {
		return Claims{}, err
	}
	sub, err := parsed.GetSubject()
	if err != nil || sub == "" {
		return Claims{}, errors.New("token tanpa subjek")
	}
	iat, err := parsed.GetIssuedAt()
	if err != nil {
		return Claims{}, errors.New("token tanpa iat")
	}
	jti, err := parsed.GetJti()
	if err != nil || jti == "" {
		return Claims{}, errors.New("token tanpa sesi")
	}
	return Claims{UserID: sub, SessionID: jti, IssuedAt: iat}, nil
}
