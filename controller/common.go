// Package controller berisi logika tiap endpoint. Semua respons berupa JSON
// {status, message, ...}; galat selalu {status:"error", message[, redirect]}.
package controller

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"crlpoksi.local/gocroot/helper"
	"crlpoksi.local/gocroot/model"
	"golang.org/x/crypto/bcrypt"
)

const (
	// bcrypt hanya memakai 72 byte pertama dan menolak lebih panjang dari itu.
	minPassword = 8
	maxPassword = 72

	pathBeranda = "/formulir/"
	pathAdmin   = "/admin/crl/"
)

// dummyHash dipakai untuk membandingkan kata sandi saat email tak dikenal,
// supaya waktu respons login tidak membocorkan keberadaan akun.
var (
	dummyOnce sync.Once
	dummyHash []byte
)

func burnPasswordCheck(password string) {
	dummyOnce.Do(func() {
		dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-untuk-menyamakan-waktu"), bcrypt.DefaultCost)
	})
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
}

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validEmail menerima hanya alamat polos ("a@b.c"), bukan bentuk "Nama <a@b.c>".
func validEmail(s string) bool {
	if len(s) > 254 {
		return false
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

func validPassword(p string) string {
	switch {
	case len(p) < minPassword:
		return "kata sandi minimal 8 karakter"
	case len(p) > maxPassword:
		return "kata sandi maksimal 72 karakter"
	}
	return ""
}

func hashPassword(p string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(h), err
}

func now() time.Time { return helper.Now().UTC() }

// nextRedirect menentukan halaman tujuan berdasarkan kelengkapan akun.
func nextRedirect(u *model.User) (string, error) {
	if u.Role == model.RoleAdmin {
		return pathAdmin, nil
	}
	if len(strings.TrimSpace(u.Affiliation)) < 2 {
		return helper.RedirectProfile, nil
	}
	e, err := helper.GetUserEnrollment(u.ID)
	if err != nil {
		if errors.Is(err, helper.ErrNoDocument) {
			return helper.RedirectEnroll, nil
		}
		return "", err
	}
	if e.Status == model.EnrollmentPending {
		return helper.RedirectPending, nil
	}
	return pathBeranda, nil
}

func inviteErrorMessage(err error) (int, string) {
	switch {
	case errors.Is(err, helper.ErrInviteInvalid):
		return http.StatusBadRequest, "kode undangan tidak valid, sudah habis, atau kedaluwarsa"
	}
	return 0, ""
}
