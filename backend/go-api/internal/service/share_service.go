package service

import (
	"crypto/rand"
	"encoding/base64"

	"github.com/google/uuid"

	"groundwork/internal/repository"
)

type ShareService interface {
	Create(parcelID, ownerID uuid.UUID) (*repository.ReportShare, error)
	List(parcelID, ownerID uuid.UUID) ([]repository.ReportShare, error)
	Revoke(parcelID, shareID, ownerID uuid.UUID) error
	Public(token string) (*repository.PublicReport, error)
}

type shareService struct {
	shares repository.ShareRepository
}

func NewShareService(shares repository.ShareRepository) ShareService {
	return &shareService{shares: shares}
}

// The token is the only thing guarding a shared report, so it is long and random: 144 bits,
// 24 characters in the URL.
func newShareToken() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *shareService) Create(parcelID, ownerID uuid.UUID) (*repository.ReportShare, error) {
	token, err := newShareToken()
	if err != nil {
		return nil, err
	}
	return s.shares.CreateForOwner(parcelID, ownerID, token)
}

func (s *shareService) List(parcelID, ownerID uuid.UUID) ([]repository.ReportShare, error) {
	return s.shares.ListForOwner(parcelID, ownerID)
}

func (s *shareService) Revoke(parcelID, shareID, ownerID uuid.UUID) error {
	return s.shares.RevokeForOwner(parcelID, shareID, ownerID)
}

// Public returns ErrShareNotFound for an unknown token and ErrShareRevoked for one turned off.
func (s *shareService) Public(token string) (*repository.PublicReport, error) {
	if len(token) < 22 || len(token) > 64 {
		return nil, repository.ErrShareNotFound
	}
	return s.shares.Public(token)
}
