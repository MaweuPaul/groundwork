package repository

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/gorm"

	"groundwork/internal/models"
)

var (
	// ErrDemoTemplateMissing means there's no template account to copy parcels from.
	ErrDemoTemplateMissing = errors.New("demo template account not found")
	// ErrDemoFull means the cap on sandboxes alive at once is reached.
	ErrDemoFull = errors.New("too many demo sandboxes in use")
)

type DemoRepository interface {
	TemplateExists(templateEmail string) (bool, error)
	CreateSandbox(in NewSandbox) (*models.User, error)
	PurgeExpired() (int, error)
}

type NewSandbox struct {
	TemplateEmail string
	TTL           time.Duration
	// Sandboxes alive at once; 0 means no cap.
	MaxActive    int
	PasswordHash string
}

type demoRepository struct {
	db *gorm.DB
}

func NewDemoRepository(db *gorm.DB) DemoRepository {
	return &demoRepository{db: db}
}

func (r *demoRepository) TemplateExists(templateEmail string) (bool, error) {
	if templateEmail == "" {
		return false, nil
	}
	var exists bool
	err := r.db.Raw(`SELECT EXISTS (SELECT 1 FROM users WHERE email = ? AND demo_expires_at IS NULL)`, templateEmail).
		Scan(&exists).Error
	return exists, err
}

// CreateSandbox makes a private account that expires after TTL, with copies of the template
// account's parcels (not their snapshots: sealed records belong to the parcel they were made
// on). Sandboxes are created one at a time, so the cap can't be overshot by a burst.
func (r *demoRepository) CreateSandbox(in NewSandbox) (*models.User, error) {
	var user models.User
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended('demo-sandboxes', 0))`).Error; err != nil {
			return err
		}

		var template struct{ ID string }
		res := tx.Raw(`SELECT id FROM users WHERE email = ? AND demo_expires_at IS NULL`, in.TemplateEmail).Scan(&template)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrDemoTemplateMissing
		}

		if in.MaxActive > 0 {
			var active int
			if err := tx.Raw(`SELECT count(*) FROM users WHERE demo_expires_at > now()`).Scan(&active).Error; err != nil {
				return err
			}
			if active >= in.MaxActive {
				return ErrDemoFull
			}
		}

		tag, err := randomTag()
		if err != nil {
			return err
		}
		if err := tx.Raw(`
			INSERT INTO users (email, username, password, first_name, last_name, role, demo_expires_at)
			VALUES (?, ?, ?, 'Demo', 'Visitor', 'asset_holder', now() + make_interval(secs => ?))
			RETURNING *`,
			"demo-"+tag+"@sandbox.groundwork.invalid", "demo-"+tag, in.PasswordHash, in.TTL.Seconds(),
		).Scan(&user).Error; err != nil {
			return err
		}

		return tx.Exec(`
			INSERT INTO parcels (owner_id, name, description, geometry, metadata)
			SELECT ?, name, description, geometry, metadata
			FROM parcels
			WHERE owner_id = ?
			ORDER BY created_at`,
			user.ID, template.ID,
		).Error
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// PurgeExpired deletes every sandbox whose time is up, with everything in it.
func (r *demoRepository) PurgeExpired() (int, error) {
	var n int
	err := r.db.Raw(`SELECT purge_expired_demo_accounts()`).Scan(&n).Error
	return n, err
}

func randomTag() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
