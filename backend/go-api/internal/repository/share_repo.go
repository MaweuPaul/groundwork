package repository

import (
	"database/sql"

	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var (
	ErrShareNotFound = errors.New("report share not found")
	ErrShareRevoked  = errors.New("report share revoked")
	// The parcel has no sealed records, so there is no report to share.
	ErrNothingToShare = errors.New("nothing sealed to share")
	ErrChainBroken    = errors.New("chain check failed")
)

// ReportShare is a public link to a parcel's report, pinned to the chain head when it was made.
type ReportShare struct {
	ID        uuid.UUID  `json:"id"`
	Token     string     `json:"token"`
	HeadSeq   int64      `json:"head_seq"`
	HeadHash  string     `json:"head_hash"`
	Records   int        `json:"records"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// PublicParcel is what a shared report shows about the parcel: no owner, no IDs.
type PublicParcel struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	AreaHa      float64        `json:"area_ha"`
	Geometry    datatypes.JSON `json:"geometry"`
	CentroidLon float64        `json:"centroid_lon"`
	CentroidLat float64        `json:"centroid_lat"`
	Region      *string        `json:"region"`
}

// PublicCheck is the chain rechecked when the shared report was opened.
type PublicCheck struct {
	// Every sealed record and group of the parcel still verifies.
	Intact bool `json:"intact"`
	// The pinned head is still at its place in the chain and every record up to it is here.
	Unchanged bool `json:"unchanged"`
	// Records sealed after the link was made; they aren't in the report.
	NewerRecords int       `json:"newer_records"`
	CheckedAt    time.Time `json:"checked_at"`
}

type PublicReport struct {
	Parcel   PublicParcel      `json:"parcel"`
	SharedAt time.Time         `json:"shared_at"`
	HeadSeq  int64             `json:"head_seq"`
	HeadHash string            `json:"head_hash"`
	Records  []SnapshotSummary `json:"records"`
	Check    PublicCheck       `json:"check"`
}

type ShareRepository interface {
	CreateForOwner(parcelID, ownerID uuid.UUID, token string) (*ReportShare, error)
	ListForOwner(parcelID, ownerID uuid.UUID) ([]ReportShare, error)
	RevokeForOwner(parcelID, shareID, ownerID uuid.UUID) error
	Public(token string) (*PublicReport, error)
}

type shareRepository struct {
	db *gorm.DB
}

func NewShareRepository(db *gorm.DB) ShareRepository {
	return &shareRepository{db: db}
}

const shareColumns = `id, token, head_seq, head_hash, records, created_at, revoked_at`

// CreateForOwner pins a new share to the parcel's current head. The chain is checked in the
// same transaction, so a link is never made to records that don't verify.
func (r *shareRepository) CreateForOwner(parcelID, ownerID uuid.UUID, token string) (*ReportShare, error) {
	var share ReportShare
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := requireOwnedParcel(tx, parcelID, ownerID); err != nil {
			return err
		}
		check, err := checkChain(tx, parcelID)
		if err != nil {
			return err
		}
		if !check.Intact {
			return ErrChainBroken
		}
		if check.HeadSeq == nil || check.HeadHash == nil || check.Records == 0 {
			return ErrNothingToShare
		}
		return tx.Raw(`
			INSERT INTO report_shares (token, parcel_id, created_by, head_seq, head_hash, records)
			VALUES (?, ?, ?, ?, ?, ?)
			RETURNING `+shareColumns,
			token, parcelID, ownerID, *check.HeadSeq, *check.HeadHash, check.Records,
		).Scan(&share).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	return &share, nil
}

// ListForOwner returns the parcel's shares, newest first, revoked ones included.
func (r *shareRepository) ListForOwner(parcelID, ownerID uuid.UUID) ([]ReportShare, error) {
	if err := requireOwnedParcel(r.db, parcelID, ownerID); err != nil {
		return nil, err
	}
	shares := []ReportShare{}
	err := r.db.Raw(`SELECT `+shareColumns+` FROM report_shares WHERE parcel_id = ? ORDER BY created_at DESC`, parcelID).
		Scan(&shares).Error
	return shares, err
}

// RevokeForOwner turns a share off. Revoking one that is already off is not an error.
func (r *shareRepository) RevokeForOwner(parcelID, shareID, ownerID uuid.UUID) error {
	if err := requireOwnedParcel(r.db, parcelID, ownerID); err != nil {
		return err
	}
	res := r.db.Exec(`
		UPDATE report_shares SET revoked_at = now()
		WHERE id = ? AND parcel_id = ? AND revoked_at IS NULL`,
		shareID, parcelID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var exists bool
		if err := r.db.Raw(`SELECT EXISTS (SELECT 1 FROM report_shares WHERE id = ? AND parcel_id = ?)`, shareID, parcelID).
			Scan(&exists).Error; err != nil {
			return err
		}
		if !exists {
			return ErrShareNotFound
		}
	}
	return nil
}

// Public reads a shared report and rechecks the chain, all from one consistent snapshot of
// the database.
func (r *shareRepository) Public(token string) (*PublicReport, error) {
	var report PublicReport
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var share struct {
			ParcelID  uuid.UUID
			HeadSeq   int64
			HeadHash  string
			Records   int
			CreatedAt time.Time
			RevokedAt *time.Time
		}
		res := tx.Raw(`SELECT parcel_id, head_seq, head_hash, records, created_at, revoked_at FROM report_shares WHERE token = ?`, token).
			Scan(&share)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrShareNotFound
		}
		if share.RevokedAt != nil {
			return ErrShareRevoked
		}

		if err := tx.Raw(`
			SELECT name, description, area_ha, ST_AsGeoJSON(geometry) AS geometry,
			       ST_X(ST_Centroid(geometry)) AS centroid_lon, ST_Y(ST_Centroid(geometry)) AS centroid_lat,
			       metadata->>'region' AS region
			FROM parcels WHERE id = ?`, share.ParcelID,
		).Scan(&report.Parcel).Error; err != nil {
			return err
		}

		check, err := checkChain(tx, share.ParcelID)
		if err != nil {
			return err
		}
		all, err := snapshotSummaries(tx, share.ParcelID)
		if err != nil {
			return err
		}

		records := []SnapshotSummary{}
		pinnedFound := false
		for _, s := range all {
			if s.Status != "completed" || s.ParcelSeq == nil || *s.ParcelSeq > share.HeadSeq {
				continue
			}
			records = append(records, s)
			if *s.ParcelSeq == share.HeadSeq && s.RecordHash != nil && *s.RecordHash == share.HeadHash {
				pinnedFound = true
			}
		}
		sort.Slice(records, func(i, j int) bool { return *records[i].ParcelSeq < *records[j].ParcelSeq })

		report.SharedAt, report.HeadSeq, report.HeadHash, report.Records = share.CreatedAt, share.HeadSeq, share.HeadHash, records
		report.Check = PublicCheck{
			Intact:       check.Intact,
			Unchanged:    pinnedFound && len(records) == share.Records,
			NewerRecords: max(check.Records-share.Records, 0),
			CheckedAt:    check.CheckedAt,
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return &report, nil
}
