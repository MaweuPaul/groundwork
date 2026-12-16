package integration

import (
	"errors"
	"github.com/google/uuid"
	"groundwork/internal/repository"
	"strings"
	"testing"
)

func TestReviewLifecycle(t *testing.T) {
	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	auditor := newUser(t, tx, "auditor")
	p := newParcel(t, tx, owner, "Review")
	var name string
	if err := tx.Raw("SELECT username FROM users WHERE id=?", auditor).Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	reviews := repository.NewReviews(tx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	denied := func(err error) {
		t.Helper()
		if !errors.Is(err, repository.ErrParcelNotFound) {
			t.Fatalf("expected denied, got %v", err)
		}
	}
	_, err := reviews.List(p.ID, auditor)
	denied(err)
	if !errors.Is(reviews.Submit(p.ID, owner, uuid.Nil, "empty", ""), repository.ErrReviewConflict) {
		t.Fatal("empty chain")
	}
	_, hash := runSnapshot(t, tx, owner, p, clearResult)
	must(reviews.Access(p.ID, owner, name, true))
	must(reviews.Submit(p.ID, owner, uuid.Nil, "vegetation cover", ""))
	var claim uuid.UUID
	must(tx.Raw("SELECT id FROM parcel_claims WHERE parcel_id=?", p.ID).Row().Scan(&claim))
	snapshots := repository.NewSnapshotRepository(tx)
	_, err = snapshots.VerifyParcelForOwner(p.ID, auditor)
	must(err)
	_, err = snapshots.ExportParcelForOwner(p.ID, auditor)
	must(err)
	_, err = repository.NewShareRepository(tx).ListForOwner(p.ID, auditor)
	denied(err)
	denied(reviews.Submit(p.ID, auditor, uuid.Nil, "not owner", ""))
	runSnapshot(t, tx, owner, p, clearResult)
	must(reviews.Submit(p.ID, auditor, claim, "clear imagery", "supported"))
	if !errors.Is(reviews.Submit(p.ID, auditor, claim, "again", "unsupported"), repository.ErrReviewConflict) {
		t.Fatal("duplicate verdict")
	}
	data, err := reviews.List(p.ID, owner)
	must(err)
	if !strings.Contains(string(data), hash) || !strings.Contains(string(data), "clear imagery") {
		t.Fatal(string(data))
	}
	must(reviews.Access(p.ID, owner, name, false))
	_, err = snapshots.VerifyParcelForOwner(p.ID, auditor)
	denied(err)
	_, err = snapshots.ExportParcelForOwner(p.ID, auditor)
	denied(err)
	denied(reviews.Submit(p.ID, auditor, claim, "revoked", "supported"))
}
