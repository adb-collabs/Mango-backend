package model

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

func TestEnrollmentAccess(t *testing.T) {
	cases := []struct {
		name string
		e    Enrollment
		ok   bool
	}{
		{"pending", Enrollment{Status: EnrollmentPending}, false},
		{"pending dengan poksi", Enrollment{Status: EnrollmentPending, PoksiID: "p"}, false},
		{"approved tanpa poksi", Enrollment{Status: EnrollmentApproved}, false},
		{"approved dengan poksi", Enrollment{Status: EnrollmentApproved, PoksiID: "p"}, true},
		{"status asing", Enrollment{Status: "hantu", PoksiID: "p"}, false},
	}
	for _, c := range cases {
		if g := c.e.HasAccess(); g != c.ok {
			t.Errorf("%s: HasAccess=%v", c.name, g)
		}
	}
}

func TestInviteCodeUsableAndState(t *testing.T) {
	past, future := t0.Add(-time.Hour), t0.Add(time.Hour)
	cases := []struct {
		name   string
		c      InviteCode
		usable bool
		state  string
	}{
		{"aktif tanpa batas", InviteCode{IsActive: true}, true, InviteStateActive},
		{"nonaktif", InviteCode{IsActive: false}, false, InviteStateDisabled},
		{"kedaluwarsa", InviteCode{IsActive: true, ExpiresAt: &past}, false, InviteStateExpired},
		{"belum kedaluwarsa", InviteCode{IsActive: true, ExpiresAt: &future}, true, InviteStateActive},
		{"kuota habis", InviteCode{IsActive: true, MaxUses: 2, UsedCount: 2}, false, InviteStateExhausted},
		{"kuota tersisa", InviteCode{IsActive: true, MaxUses: 2, UsedCount: 1}, true, InviteStateActive},
		{"nonaktif menang atas kedaluwarsa", InviteCode{IsActive: false, ExpiresAt: &past}, false, InviteStateDisabled},
	}
	for _, c := range cases {
		if g := c.c.IsUsable(t0); g != c.usable {
			t.Errorf("%s: IsUsable=%v", c.name, g)
		}
		if g := c.c.State(t0); g != c.state {
			t.Errorf("%s: State=%s", c.name, g)
		}
	}
}

func TestAuthMethods(t *testing.T) {
	u := User{PasswordHash: "x", GoogleSub: "g"}
	if m := u.AuthMethods(); len(m) != 2 {
		t.Errorf("seharusnya 2 metode: %v", m)
	}
	if m := (&User{}).AuthMethods(); len(m) != 0 {
		t.Errorf("akun kosong seharusnya tanpa metode: %v", m)
	}
}
