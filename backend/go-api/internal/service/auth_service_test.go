package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"groundwork/internal/models"
)

type fakeUserRepo struct {
	created []*models.User
	byEmail map[string]*models.User
}

func (f *fakeUserRepo) Create(user *models.User) error {
	user.ID = uuid.New()
	f.created = append(f.created, user)
	return nil
}
func (f *fakeUserRepo) GetByID(uuid.UUID) (*models.User, error)    { return nil, nil }
func (f *fakeUserRepo) GetByEmail(e string) (*models.User, error)  { return f.byEmail[e], nil }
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

// An unknown email must cost the same bcrypt work as a wrong password, or response times
// reveal which emails are registered. Counts the work instead of timing it.
func TestLoginDoesTheSameWorkForUnknownEmails(t *testing.T) {
	hash, err := hashPassword("Correct-horse1")
	if err != nil {
		t.Fatal(err)
	}
	users := &fakeUserRepo{byEmail: map[string]*models.User{"known@b.test": {ID: uuid.New(), Password: hash}}}

	cases := []struct {
		name, email, password string
		want                  error
	}{
		{"right password", "known@b.test", "Correct-horse1", nil},
		{"wrong password", "known@b.test", "Wrong-horse1", ErrInvalidCredentials},
		{"unknown email", "nobody@b.test", "Correct-horse1", ErrInvalidCredentials},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewAuthService(users, fakeTokens{}, DemoSettings{}).(*authService)
			var costs []int
			svc.comparePassword = func(hash, password []byte) error {
				cost, err := bcrypt.Cost(hash)
				if err != nil {
					t.Fatalf("compared against an invalid hash: %v", err)
				}
				costs = append(costs, cost)
				return bcrypt.CompareHashAndPassword(hash, password)
			}
			if _, _, err := svc.Login(tc.email, tc.password); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(costs) != 1 || costs[0] != bcrypt.DefaultCost {
				t.Errorf("bcrypt costs = %v, want one comparison at %d", costs, bcrypt.DefaultCost)
			}
		})
	}

	t.Run("a match with the decoy still fails", func(t *testing.T) {
		svc := NewAuthService(users, fakeTokens{}, DemoSettings{}).(*authService)
		svc.comparePassword = func(_, _ []byte) error { return nil }
		if _, _, err := svc.Login("nobody@b.test", "anything"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("err = %v, want ErrInvalidCredentials", err)
		}
	})
}
