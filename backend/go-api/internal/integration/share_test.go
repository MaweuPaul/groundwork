package integration

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"groundwork/internal/repository"
	"groundwork/internal/service"
)

func TestReportShares(t *testing.T) {
	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	stranger := newUser(t, tx, "asset_holder")
	parcel := newParcel(t, tx, owner, "Shared parcel")
	shares := service.NewShareService(repository.NewShareRepository(tx))

	if _, err := shares.Create(parcel.ID, owner); !errors.Is(err, repository.ErrNothingToShare) {
		t.Fatalf("share with nothing sealed: err = %v", err)
	}

	first, _ := runSnapshot(t, tx, owner, parcel, clearResult)
	_, head := runSnapshot(t, tx, owner, parcel, clearResult)

	if _, err := shares.Create(parcel.ID, stranger); !errors.Is(err, repository.ErrParcelNotFound) {
		t.Fatalf("share someone else's parcel: err = %v", err)
	}

	share, err := shares.Create(parcel.ID, owner)
	if err != nil {
		t.Fatal(err)
	}
	if share.HeadSeq != 2 || share.HeadHash != head || share.Records != 2 || len(share.Token) != 24 || share.RevokedAt != nil {
		t.Fatalf("share = %+v", share)
	}

	report, err := shares.Public(share.Token)
	if err != nil {
		t.Fatal(err)
	}
	if report.Parcel.Name != "Shared parcel" || len(report.Parcel.Geometry) == 0 || report.HeadHash != head {
		t.Errorf("report = %+v", report)
	}
	if len(report.Records) != 2 || *report.Records[0].ParcelSeq != 1 || *report.Records[1].ParcelSeq != 2 {
		t.Fatalf("records = %+v", report.Records)
	}
	if !report.Check.Intact || !report.Check.Unchanged || report.Check.NewerRecords != 0 {
		t.Errorf("fresh share check = %+v", report.Check)
	}

	// A record sealed after the link was made stays out of the report.
	runSnapshot(t, tx, owner, parcel, clearResult)
	report, err = shares.Public(share.Token)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Records) != 2 || !report.Check.Intact || !report.Check.Unchanged || report.Check.NewerRecords != 1 {
		t.Errorf("after a newer record: %d records, check = %+v", len(report.Records), report.Check)
	}

	inSavepoint(t, tx, "tamper_shared", func() {
		withoutTriggers(t, tx, "measurements", `UPDATE measurements SET value = 0.95 WHERE snapshot_id = ?`, first)
		report, err := shares.Public(share.Token)
		if err != nil {
			t.Fatal(err)
		}
		if report.Check.Intact {
			t.Errorf("tampered record still reads intact: %+v", report.Check)
		}
		if _, err := shares.Create(parcel.ID, owner); !errors.Is(err, repository.ErrChainBroken) {
			t.Errorf("share a broken chain: err = %v", err)
		}
	})

	list, err := shares.List(parcel.ID, owner)
	if err != nil || len(list) != 1 || list[0].ID != share.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := shares.List(parcel.ID, stranger); !errors.Is(err, repository.ErrParcelNotFound) {
		t.Errorf("list someone else's shares: err = %v", err)
	}

	if err := shares.Revoke(parcel.ID, share.ID, stranger); !errors.Is(err, repository.ErrParcelNotFound) {
		t.Errorf("revoke someone else's share: err = %v", err)
	}
	if err := shares.Revoke(parcel.ID, uuid.New(), owner); !errors.Is(err, repository.ErrShareNotFound) {
		t.Errorf("revoke an unknown share: err = %v", err)
	}
	if err := shares.Revoke(parcel.ID, share.ID, owner); err != nil {
		t.Fatal(err)
	}
	if err := shares.Revoke(parcel.ID, share.ID, owner); err != nil {
		t.Errorf("revoke twice: err = %v", err)
	}
	if _, err := shares.Public(share.Token); !errors.Is(err, repository.ErrShareRevoked) {
		t.Errorf("revoked link: err = %v", err)
	}
	if _, err := shares.Public("no-such-token-0000000000"); !errors.Is(err, repository.ErrShareNotFound) {
		t.Errorf("unknown link: err = %v", err)
	}
	if _, err := shares.Public("short"); !errors.Is(err, repository.ErrShareNotFound) {
		t.Errorf("malformed link: err = %v", err)
	}
}

func TestReportSharesAreFixed(t *testing.T) {
	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	parcel := newParcel(t, tx, owner, "Fixed share")
	runSnapshot(t, tx, owner, parcel, clearResult)
	share, err := repository.NewShareRepository(tx).CreateForOwner(parcel.ID, owner, "fixed-share-token-000000")
	if err != nil {
		t.Fatal(err)
	}

	expectError(t, tx, "can only be revoked", func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE report_shares SET head_hash = repeat('f', 64) WHERE id = ?`, share.ID).Error
	})
	if err := tx.Exec(`UPDATE report_shares SET revoked_at = now() WHERE id = ?`, share.ID).Error; err != nil {
		t.Fatal(err)
	}
	expectError(t, tx, "stays revoked", func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE report_shares SET revoked_at = NULL WHERE id = ?`, share.ID).Error
	})
}
