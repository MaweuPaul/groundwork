// Command checkpoint captures permanent parcel heads for independent custody.
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"groundwork/internal/database"
)

type head struct {
	Parcel uuid.UUID `json:"parcel"`
	Seq    int64     `json:"seq"`
	Hash   string    `json:"hash"`
}
type manifest struct {
	Format string    `json:"format"`
	At     time.Time `json:"at"`
	Heads  []head    `json:"heads"`
}

const format = "groundwork-checkpoint-v1"

func capture(db *gorm.DB, previous *manifest) (manifest, error) {
	m := manifest{Format: format, Heads: []head{}}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT now()").Row().Scan(&m.At); err != nil {
			return err
		}
		// Demo sandboxes expire by design. Keep empty permanent parcels in the manifest.
		if err := tx.Raw(`SELECT p.id AS parcel,coalesce(h.seq,0) AS seq,coalesce(h.hash,'') AS hash
 FROM parcels p JOIN users u ON u.id=p.owner_id
 LEFT JOIN parcel_chain_heads h ON h.parcel_id=p.id
 WHERE u.demo_expires_at IS NULL ORDER BY p.id`).Scan(&m.Heads).Error; err != nil {
			return err
		}
		var broken bool
		if err := tx.Raw(`SELECT EXISTS(SELECT FROM parcels p JOIN users u ON u.id=p.owner_id
 CROSS JOIN LATERAL verify_parcel_chain(p.id) v WHERE u.demo_expires_at IS NULL)`).Scan(&broken).Error; err != nil {
			return err
		}
		if broken {
			return errors.New("parcel chain verification failed")
		}
		if previous == nil {
			return nil
		}
		if previous.Format != format || previous.Heads == nil || previous.At.IsZero() || previous.At.After(m.At) {
			return errors.New("invalid checkpoint")
		}
		current := map[uuid.UUID]head{}
		for _, h := range m.Heads {
			current[h.Parcel] = h
		}
		for _, old := range previous.Heads {
			h, ok := current[old.Parcel]
			if !ok || old.Seq < 0 || h.Seq < old.Seq {
				return fmt.Errorf("missing or shortened parcel %s", old.Parcel)
			}
			if old.Seq == 0 && old.Hash == "" {
				continue
			}
			var found bool
			if err := tx.Raw(`SELECT EXISTS(SELECT FROM snapshots WHERE parcel_id=? AND parcel_seq=? AND record_hash=? AND status='completed')`, old.Parcel, old.Seq, old.Hash).Scan(&found).Error; err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("changed history for parcel %s", old.Parcel)
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return m, err
}

func run() error {
	out := flag.String("out", "", "new checkpoint file")
	prior := flag.String("previous", "", "previous trusted checkpoint")
	flag.Parse()
	if *out == "" || os.Getenv("DATABASE_URL") == "" {
		return errors.New("set DATABASE_URL and specify -out")
	}
	var prev *manifest
	if *prior != "" {
		raw, err := os.ReadFile(*prior)
		if err != nil {
			return err
		}
		prev = &manifest{}
		if err = json.Unmarshal(raw, prev); err != nil {
			return err
		}
	}
	db, err := database.Connect(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer database.Close(db)
	m, err := capture(db, prev)
	if err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(data), *out)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
