package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Reviews struct{ db *gorm.DB }

func NewReviews(db *gorm.DB) *Reviews { return &Reviews{db} }

var ErrReviewConflict = errors.New("check the chain and claim, then refresh before submitting")
var ErrUnknownAuditor = errors.New("enter an existing auditor's username")

func requireReadableParcel(db *gorm.DB, parcel, viewer uuid.UUID) error {
	var allowed bool
	if err := db.Raw("SELECT can_read_parcel(?, ?)", parcel, viewer).Scan(&allowed).Error; err != nil {
		return err
	}
	if !allowed {
		return ErrParcelNotFound
	}
	return nil
}

// Only the owner sees the grant list. Past verdicts remain visible after revocation.
func (r *Reviews) List(parcel, viewer uuid.UUID) (json.RawMessage, error) {
	var data string
	res := r.db.Raw(`
 SELECT json_build_object(
 'auditors', CASE WHEN p.owner_id = ? THEN ARRAY(
   SELECT u.username FROM parcel_access a JOIN users u ON u.id=a.auditor_id
   WHERE a.parcel_id=p.id ORDER BY u.username) END,
 'claims', ARRAY(
   SELECT json_build_object('id',c.id,'statement',c.statement,'created_at',c.created_at,
   'head_seq',c.head_seq,'head_hash',c.head_hash,'verdicts', ARRAY(
     SELECT json_build_object('auditor',u.username,'mine',u.id=?,'decision',v.decision,
       'reason',v.reason,'decided_at',v.decided_at)
     FROM claim_verdicts v JOIN users u ON u.id=v.auditor_id
     WHERE v.claim_id=c.id ORDER BY v.decided_at))
   FROM parcel_claims c WHERE c.parcel_id=p.id ORDER BY c.created_at DESC)
 )::text FROM parcels p WHERE p.id=? AND can_read_parcel(p.id,?)`, viewer, viewer, parcel, viewer).Scan(&data)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrParcelNotFound
	}
	return json.RawMessage(data), nil
}

func (r *Reviews) Access(parcel, owner uuid.UUID, username string, grant bool) error {
	if err := requireOwnedParcel(r.db, parcel, owner); err != nil {
		return err
	}
	if !grant {
		return r.db.Exec(`DELETE FROM parcel_access WHERE parcel_id=? AND auditor_id=(SELECT id FROM users WHERE username=?)`, parcel, username).Error
	}
	res := r.db.Exec(`INSERT INTO parcel_access(parcel_id,auditor_id)
 SELECT ?,id FROM users WHERE username=? AND role='auditor' AND demo_expires_at IS NULL
 ON CONFLICT DO NOTHING`, parcel, username)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		var exists bool
		if err := r.db.Raw(`SELECT EXISTS(SELECT FROM parcel_access a JOIN users u ON u.id=a.auditor_id WHERE parcel_id=? AND username=?)`, parcel, username).Scan(&exists).Error; err != nil {
			return err
		}
		if !exists {
			return ErrUnknownAuditor
		}
	}
	return nil
}

// A verdict addresses the original prefix, even after new evidence arrives.
func (r *Reviews) Submit(parcel, actor, claim uuid.UUID, text, decision string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if claim == uuid.Nil {
			if err := requireOwnedParcel(tx, parcel, actor); err != nil {
				return err
			}
		} else {
			var id uuid.UUID
			res := tx.Raw(`SELECT a.auditor_id FROM parcel_access a JOIN users u ON u.id=a.auditor_id
 WHERE parcel_id=? AND auditor_id=? AND u.role='auditor' FOR SHARE OF a`, parcel, actor).Row().Scan(&id)
			if errors.Is(res, sql.ErrNoRows) {
				return ErrParcelNotFound
			}
			if res != nil {
				return res
			}
		}
		check, err := checkChain(tx, parcel)
		if err != nil {
			return err
		}
		if !check.Intact || check.HeadSeq == nil || check.HeadHash == nil {
			return ErrReviewConflict
		}
		if claim == uuid.Nil {
			return tx.Exec(`INSERT INTO parcel_claims(parcel_id,statement,head_seq,head_hash) VALUES(?,?,?,?)`, parcel, text, *check.HeadSeq, *check.HeadHash).Error
		}
		res := tx.Exec(`INSERT INTO claim_verdicts(claim_id,auditor_id,decision,reason)
 SELECT c.id,?,?,? FROM parcel_claims c JOIN snapshots s ON s.parcel_id=c.parcel_id
 AND s.parcel_seq=c.head_seq AND s.record_hash=c.head_hash AND s.status='completed'
 WHERE c.id=? AND c.parcel_id=? ON CONFLICT DO NOTHING`, actor, decision, text, claim, parcel)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrReviewConflict
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
}
