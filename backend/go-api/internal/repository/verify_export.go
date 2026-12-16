package repository

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const auditExportFormat = "groundwork-audit-export-v1"

type AuditExport struct {
	Format     string            `json:"format"` // "groundwork-audit-export-v1"
	ExportedAt time.Time         `json:"exported_at"`
	Parcel     ExportParcel      `json:"parcel"`
	ChainHead  *ExportHead       `json:"chain_head"` // nil if nothing sealed yet
	Manifests  map[string]string `json:"manifests"`  // methodology_id -> manifest text
	Records    []ExportRecord    `json:"records"`
}

type ExportParcel struct {
	ID       uuid.UUID       `json:"id"`
	ShortID  string          `json:"short_id"`
	Name     string          `json:"name"`
	Geometry json.RawMessage `json:"geometry_geojson"`
}

type ExportHead struct {
	Seq  int64  `json:"seq"`
	Hash string `json:"hash"`
}

type ExportRecord struct {
	ShortID         string    `json:"short_id"`
	ParcelSeq       *int64    `json:"parcel_seq"` // nil for records sealed before per-parcel chains
	ChainSeq        *int64    `json:"chain_seq"`
	RecordFormat    int       `json:"record_format"`
	MethodologyID   uuid.UUID `json:"methodology_id"`
	RecordHash      string    `json:"record_hash"`
	PrevRecordHash  string    `json:"prev_record_hash"`
	GeometryEWKBHex string    `json:"geometry_ewkb_hex"`
	RecordText      string    `json:"record_text"`
}

// ExportParcelForOwner returns everything needed to recheck a parcel's sealed records without
// the server: each record's exact hashed text, its frozen boundary, the manifests and the chain
// head. One read-only snapshot of the database, so a record sealed mid-export can't appear
// without the head moving with it. Returns ErrParcelNotFound for someone else's parcel.
func (r *snapshotRepository) ExportParcelForOwner(parcelID, ownerID uuid.UUID) (*AuditExport, error) {
	export := &AuditExport{
		Format:    auditExportFormat,
		Manifests: map[string]string{},
		Records:   []ExportRecord{},
	}

	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := requireReadableParcel(tx, parcelID, ownerID); err != nil {
			return err
		}

		var parcel struct {
			ID         uuid.UUID
			ShortID    string
			Name       string
			Geometry   string
			ExportedAt time.Time
		}
		if err := tx.Raw(`
			SELECT id, short_id, name, ST_AsGeoJSON(geometry) AS geometry, now() AS exported_at
			FROM parcels
			WHERE id = ?`,
			parcelID,
		).Scan(&parcel).Error; err != nil {
			return err
		}
		export.ExportedAt = parcel.ExportedAt.UTC()
		export.Parcel = ExportParcel{
			ID:       parcel.ID,
			ShortID:  parcel.ShortID,
			Name:     parcel.Name,
			Geometry: json.RawMessage(parcel.Geometry),
		}

		// The same records in the same order as verify_parcel_chain.
		if err := tx.Raw(`
			SELECT s.short_id, s.parcel_seq, s.chain_seq, s.record_format, s.methodology_id,
			       s.record_hash, s.prev_record_hash,
			       encode(ST_AsEWKB(s.parcel_geometry, 'NDR'), 'hex') AS geometry_ewkb_hex,
			       snapshot_record_text(s.id, s.completed_at, s.prev_record_hash) AS record_text
			FROM snapshots s
			WHERE s.parcel_id = ? AND s.status = 'completed'
			ORDER BY s.parcel_seq NULLS FIRST, s.chain_seq`,
			parcelID,
		).Scan(&export.Records).Error; err != nil {
			return err
		}

		var manifests []struct {
			ID   uuid.UUID
			Text string
		}
		if err := tx.Raw(`
			SELECT m.id, methodology_manifest_text(m.id) AS text
			FROM methodologies m
			WHERE m.id IN (
				SELECT methodology_id FROM snapshots
				WHERE parcel_id = ? AND status = 'completed'
			)`,
			parcelID,
		).Scan(&manifests).Error; err != nil {
			return err
		}
		for _, m := range manifests {
			export.Manifests[m.ID.String()] = m.Text
		}
		var head ExportHead
		res := tx.Raw(`SELECT seq, hash FROM parcel_chain_heads WHERE parcel_id = ?`, parcelID).Scan(&head)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			export.ChainHead = &head
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return export, nil
}
