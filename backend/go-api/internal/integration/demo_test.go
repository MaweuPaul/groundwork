package integration

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"groundwork/internal/repository"
	"groundwork/internal/service"
)

func demoService(tx *gorm.DB, template string, ttl time.Duration, maxActive int) service.AuthService {
	tokens := service.NewTokenService(repository.NewRefreshTokenRepository(tx),
		[]byte(strings.Repeat("k", 32)), time.Minute, time.Hour)
	return service.NewAuthService(repository.NewUserRepository(tx), tokens, service.DemoSettings{
		Repo:          repository.NewDemoRepository(tx),
		TemplateEmail: template,
		TTL:           ttl,
		MaxActive:     maxActive,
	})
}

// newTemplate makes a template account with two parcels and returns its email.
func newTemplate(t *testing.T, tx *gorm.DB) (uuid.UUID, string) {
	t.Helper()
	id := newUser(t, tx, "asset_holder")
	newParcel(t, tx, id, "Sample farm A")
	newParcel(t, tx, id, "Sample farm B")
	var email string
	if err := tx.Raw(`SELECT email FROM users WHERE id = ?`, id).Scan(&email).Error; err != nil {
		t.Fatal(err)
	}
	return id, email
}

func count(t *testing.T, tx *gorm.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.Raw(query, args...).Scan(&n).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestEachDemoGetsItsOwnSandbox(t *testing.T) {
	tx := begin(t)
	templateID, email := newTemplate(t, tx)
	auth := demoService(tx, " "+strings.ToUpper(email)+" ", time.Hour, 0)

	if ok, err := auth.DemoAvailable(); err != nil || !ok {
		t.Fatalf("DemoAvailable = %v, %v; want true", ok, err)
	}
	first, pair, err := auth.Demo()
	if err != nil {
		t.Fatalf("Demo: %v", err)
	}
	second, _, err := auth.Demo()
	if err != nil {
		t.Fatalf("second Demo: %v", err)
	}

	if first.ID == second.ID || first.ID == templateID {
		t.Fatalf("visitors share an account: %s, %s (template %s)", first.ID, second.ID, templateID)
	}
	if first.DemoExpiresAt == nil || time.Until(*first.DemoExpiresAt) < 59*time.Minute {
		t.Fatalf("sandbox expires at %v; want about an hour from now", first.DemoExpiresAt)
	}
	for _, u := range []uuid.UUID{first.ID, second.ID} {
		if n := count(t, tx, `SELECT count(*) FROM parcels WHERE owner_id = ? AND name LIKE 'Sample farm %'`, u); n != 2 {
			t.Fatalf("sandbox %s has %d sample parcels; want 2", u, n)
		}
	}
	if n := count(t, tx, `SELECT count(*) FROM parcels WHERE owner_id = ?`, templateID); n != 2 {
		t.Fatalf("template has %d parcels after two demos; want its 2 untouched", n)
	}
	if _, err := auth.Refresh(pair.RefreshToken); err != nil {
		t.Fatalf("the sandbox's refresh token doesn't work: %v", err)
	}
}

func TestDemoIsOffWithoutATemplate(t *testing.T) {
	tx := begin(t)
	for name, email := range map[string]string{"not configured": "", "no such account": uuid.NewString() + "@example.test"} {
		auth := demoService(tx, email, time.Hour, 0)
		if ok, err := auth.DemoAvailable(); err != nil || ok {
			t.Errorf("%s: DemoAvailable = %v, %v; want false", name, ok, err)
		}
		if _, _, err := auth.Demo(); !errors.Is(err, service.ErrDemoUnavailable) {
			t.Errorf("%s: Demo error = %v; want ErrDemoUnavailable", name, err)
		}
	}
}

func TestDemoCapsSandboxesAliveAtOnce(t *testing.T) {
	tx := begin(t)
	_, email := newTemplate(t, tx)
	active := count(t, tx, `SELECT count(*) FROM users WHERE demo_expires_at > now()`)
	auth := demoService(tx, email, time.Hour, active+1)

	if _, _, err := auth.Demo(); err != nil {
		t.Fatalf("Demo under the cap: %v", err)
	}
	if _, _, err := auth.Demo(); !errors.Is(err, service.ErrDemoBusy) {
		t.Fatalf("Demo at the cap: %v; want ErrDemoBusy", err)
	}
}

func TestSandboxHasItsOwnSnapshotAllowance(t *testing.T) {
	tx := begin(t)
	_, email := newTemplate(t, tx)
	sandbox, _, err := demoService(tx, email, time.Hour, 0).Demo()
	if err != nil {
		t.Fatal(err)
	}
	var parcel struct{ ID uuid.UUID }
	if err := tx.Raw(`SELECT id FROM parcels WHERE owner_id = ? LIMIT 1`, sandbox.ID).Scan(&parcel).Error; err != nil {
		t.Fatal(err)
	}
	parcelID := parcel.ID

	m := ndvi(t, tx)
	snapshots := repository.NewSnapshotRepository(tx)
	limits := repository.Limits{PerDay: 30, DemoPerDay: 1}
	for i, month := range []string{"2026-08", "2026-09"} {
		_, err := snapshots.CreateWithJob(repository.NewSnapshot{
			ParcelID: parcelID, OwnerID: sandbox.ID, MethodologyID: m.ID, MethodologyVersion: m.Version,
			DateStart: day(month + "-01"), DateEnd: day(month + "-28"), Limits: limits,
		})
		var limit *repository.LimitError
		switch {
		case i == 0 && err != nil:
			t.Fatalf("first sandbox snapshot: %v", err)
		case i == 1 && !errors.As(err, &limit):
			t.Fatalf("second sandbox snapshot: %v; want the demo limit", err)
		case i == 1 && !strings.Contains(limit.Message, "demo"):
			t.Fatalf("limit message %q doesn't mention the demo", limit.Message)
		}
	}
}

func TestPurgeDeletesExpiredSandboxesWithSealedRecords(t *testing.T) {
	tx := begin(t)
	_, email := newTemplate(t, tx)
	expired, _, err := demoService(tx, email, -time.Second, 0).Demo()
	if err != nil {
		t.Fatal(err)
	}
	alive, _, err := demoService(tx, email, time.Hour, 0).Demo()
	if err != nil {
		t.Fatal(err)
	}

	// A real account's sealed record and an expired sandbox's, side by side.
	realOwner := newUser(t, tx, "asset_holder")
	realSnapshot, _ := runSnapshot(t, tx, realOwner, newParcel(t, tx, realOwner, "Real farm"), clearResult)
	var sandboxParcel = newParcel(t, tx, expired.ID, "Visitor's own parcel")
	sandboxSnapshot, _ := runSnapshot(t, tx, expired.ID, sandboxParcel, clearResult)
	if _, err := repository.NewShareRepository(tx).CreateForOwner(sandboxParcel.ID, expired.ID, "sandbox-share-token-0000"); err != nil {
		t.Fatal(err)
	}

	n, err := repository.NewDemoRepository(tx).PurgeExpired()
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n < 1 {
		t.Fatalf("purged %d sandboxes; want at least the expired one", n)
	}

	if count(t, tx, `SELECT count(*) FROM users WHERE id = ?`, expired.ID) != 0 ||
		count(t, tx, `SELECT count(*) FROM parcels WHERE owner_id = ?`, expired.ID) != 0 ||
		count(t, tx, `SELECT count(*) FROM snapshots WHERE id = ?`, sandboxSnapshot) != 0 ||
		count(t, tx, `SELECT count(*) FROM measurements WHERE snapshot_id = ?`, sandboxSnapshot) != 0 ||
		count(t, tx, `SELECT count(*) FROM parcel_chain_heads WHERE parcel_id = ?`, sandboxParcel.ID) != 0 ||
		count(t, tx, `SELECT count(*) FROM report_shares WHERE parcel_id = ?`, sandboxParcel.ID) != 0 {
		t.Fatal("the expired sandbox, or part of it, survived the purge")
	}
	if count(t, tx, `SELECT count(*) FROM users WHERE id = ?`, alive.ID) != 1 {
		t.Fatal("a sandbox with time left was purged")
	}
	if count(t, tx, `SELECT count(*) FROM snapshots WHERE id = ? AND status = 'completed'`, realSnapshot) != 1 {
		t.Fatal("a real account's sealed snapshot was purged")
	}
	if problems := chainProblems(t, tx); len(problems) != 0 {
		t.Fatalf("chain problems after the purge: %v", problems)
	}
}

func TestPurgeWaitsForASnapshotBeingComputed(t *testing.T) {
	tx := begin(t)
	_, email := newTemplate(t, tx)
	expired, _, err := demoService(tx, email, -time.Second, 0).Demo()
	if err != nil {
		t.Fatal(err)
	}
	queueSnapshot(t, tx, expired.ID, newParcel(t, tx, expired.ID, "Busy parcel"), nil)
	if job := claim(t, tx, worker); job == nil {
		t.Fatal("nothing to claim")
	}

	if _, err := repository.NewDemoRepository(tx).PurgeExpired(); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if count(t, tx, `SELECT count(*) FROM users WHERE id = ?`, expired.ID) != 1 {
		t.Fatal("a sandbox was purged while the worker was computing its snapshot")
	}
}

func TestSealedRecordsStayUndeletableOutsideThePurge(t *testing.T) {
	tx := begin(t)
	owner := newUser(t, tx, "asset_holder")
	snapshot, _ := runSnapshot(t, tx, owner, newParcel(t, tx, owner, "Real farm"), clearResult)

	// Even with the purge's setting switched on by hand, a real account's record can't go.
	expectError(t, tx, "Completed snapshots cannot be deleted", func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('groundwork.purging_demo', 'on', true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM snapshots WHERE id = ?`, snapshot).Error
	})

	// And a real account can't be turned into an expired sandbox to get around that.
	expectError(t, tx, "demo_expires_at is set when a sandbox is created", func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE users SET demo_expires_at = now() - interval '1 hour' WHERE id = ?`, owner).Error
	})
}
