package service

import (
	"errors"
	"strings"
	"unicode/utf8"

	"groundwork/internal/models"
	"groundwork/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrMissingFields      = errors.New("missing required fields")
	ErrEmailTaken         = errors.New("email already registered")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidRole        = errors.New("role must be auditor or asset_holder")
	ErrDemoUnavailable    = errors.New("the demo is not available")
	ErrWeakPassword       = errors.New("password must be at least 10 characters, with an uppercase letter and a number")
	ErrPasswordTooLong    = errors.New("password must be at most 72 bytes")
)

const minPasswordLength = 10

// bcrypt only reads the first 72 bytes, and refuses longer input.
const maxPasswordBytes = 72

// checkPassword enforces the same rule as the register form, since the API can be called
// without it.
func checkPassword(password string) error {
	if len(password) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	var upper, digit bool
	for _, r := range password {
		upper = upper || (r >= 'A' && r <= 'Z')
		digit = digit || (r >= '0' && r <= '9')
	}
	if utf8.RuneCountInString(password) < minPasswordLength || !upper || !digit {
		return ErrWeakPassword
	}
	return nil
}

type AuthService interface {
	Register(email, password, firstName, lastName, username string, role models.UserRole) (*models.User, *TokenPair, error)
	Refresh(rawRefreshToken string) (*TokenPair, error)
	Logout(rawRefreshToken string) error
	Login(email, password string) (*models.User, *TokenPair, error)
	DemoAvailable() (bool, error)
	Demo() (*models.User, *TokenPair, error)
}

type authService struct {
	users     repository.UserRepository
	tokens    TokenService
	demoEmail string
}

func NewAuthService(users repository.UserRepository, tokens TokenService, demoEmail string) AuthService {
	return &authService{users: users, tokens: tokens, demoEmail: normalizeEmail(demoEmail)}
}

// Register creates a new user and logs them in straight away.
func (s *authService) Register(email, password, firstName, lastName, username string, role models.UserRole) (*models.User, *TokenPair, error) {
	user, err := s.createUser(email, password, firstName, lastName, username, role)
	if err != nil {
		return nil, nil, err
	}

	pair, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, nil, err
	}

	return user, pair, nil
}

// Login returns ErrInvalidCredentials for both an unknown email and a wrong
// password, so callers can't use it to find out which emails are registered.
func (s *authService) Login(email, password string) (*models.User, *TokenPair, error) {
	user, err := s.users.GetByEmail(normalizeEmail(email))
	if err != nil {
		return nil, nil, err
	}
	if user == nil {
		return nil, nil, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return nil, nil, ErrInvalidCredentials
	}

	pair, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, nil, err
	}

	return user, pair, nil
}

// Demo signs in as the shared demo account without a password, so visitors can try the
// product without registering. Off unless DEMO_EMAIL names an existing account.
func (s *authService) Demo() (*models.User, *TokenPair, error) {
	user, err := s.demoUser()
	if err != nil {
		return nil, nil, err
	}
	if user == nil {
		return nil, nil, ErrDemoUnavailable
	}

	pair, err := s.tokens.Issue(user.ID)
	if err != nil {
		return nil, nil, err
	}
	return user, pair, nil
}

func (s *authService) DemoAvailable() (bool, error) {
	user, err := s.demoUser()
	return user != nil, err
}

func (s *authService) demoUser() (*models.User, error) {
	if s.demoEmail == "" {
		return nil, nil
	}
	return s.users.GetByEmail(s.demoEmail)
}

func (s *authService) Refresh(rawRefreshToken string) (*TokenPair, error) {
	return s.tokens.Rotate(rawRefreshToken)
}

func (s *authService) Logout(rawRefreshToken string) error {
	return s.tokens.Revoke(rawRefreshToken)
}

func (s *authService) createUser(email, password, firstName, lastName, username string, role models.UserRole) (*models.User, error) {
	email = normalizeEmail(email)

	// check if all required fields are provided
	if email == "" || password == "" || firstName == "" || lastName == "" || username == "" {
		return nil, ErrMissingFields
	}

	if !role.Valid() {
		return nil, ErrInvalidRole
	}

	if err := checkPassword(password); err != nil {
		return nil, err
	}

	// check if user exists
	existing, err := s.users.GetByEmail(email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrEmailTaken
	}

	existing, err = s.users.GetByUsername(username)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrUsernameTaken
	}

	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Email:     email,
		Password:  hash,
		FirstName: firstName,
		LastName:  lastName,
		Username:  username,
		Role:      role,
	}
	if err := s.users.Create(user); err != nil {
		return nil, err
	}

	return user, nil
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// normalizeEmail makes "Juma@Mail.com " and "juma@mail.com" the same account.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
