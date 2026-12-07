package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"groundwork/internal/models"
)

type fakeUserRepo struct {
	created []*models.User
}

func (f *fakeUserRepo) Create(user *models.User) error {
	user.ID = uuid.New()
	f.created = append(f.created, user)
	return nil
}
func (f *fakeUserRepo) GetByID(uuid.UUID) (*models.User, error)    { return nil, nil }
func (f *fakeUserRepo) GetByEmail(string) (*models.User, error)    { return nil, nil }
func (f *fakeUserRepo) GetByUsername(string) (*models.User, error) { return nil, nil }

type fakeTokens struct{}

func (fakeTokens) Issue(uuid.UUID) (*TokenPair, error)   { return &TokenPair{}, nil }
func (fakeTokens) Rotate(string) (*TokenPair, error)     { return nil, nil }
func (fakeTokens) Revoke(string) error                   { return nil }
func (fakeTokens) ParseAccess(string) (uuid.UUID, error) { return uuid.Nil, nil }

func TestRegisterEnforcesPasswordRule(t *testing.T) {
	cases := []struct {
		name     string
		password string
		want     error
	}{
		{"one letter", "a", ErrWeakPassword},
		{"nine characters", "Abcdefgh1", ErrWeakPassword},
		{"no uppercase", "abcdefghij1", ErrWeakPassword},
		{"no number", "Abcdefghijk", ErrWeakPassword},
		{"over 72 bytes", "A1" + strings.Repeat("x", 71), ErrPasswordTooLong},
		{"ten with both", "Abcdefghi1", nil},
		{"multibyte counts characters", "Abéèêëìíî1", nil},
		{"short despite multibyte", "Abéèêëìí1", ErrWeakPassword},
		{"exactly 72 bytes", "A1" + strings.Repeat("x", 70), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			users := &fakeUserRepo{}
			svc := NewAuthService(users, fakeTokens{}, DemoSettings{})
			_, _, err := svc.Register("a@b.test", tc.password, "A", "B", "ab", models.RoleAssetHolder)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want != nil && len(users.created) != 0 {
				t.Fatal("a user was created despite the refused password")
			}
		})
	}
}
