-- ============================================================
-- Report shares
--
-- A public link to a parcel's report, pinned to the parcel's
-- chain head when the link was made. The public page shows only
-- the records up to that head and rechecks the chain each time
-- it opens, so a reader can see the report is the one that was
-- shared and that nothing in it has changed since.
--
-- A share is fixed once made. Revoking sets revoked_at and keeps
-- the row, so the link can say it was turned off instead of
-- looking like a mistyped address. Deleting the parcel (only the
-- demo purge can) deletes its shares.
-- ============================================================

CREATE TABLE report_shares (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token      TEXT NOT NULL UNIQUE CHECK (length(token) >= 22),
    parcel_id  UUID NOT NULL REFERENCES parcels(id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    head_seq   BIGINT NOT NULL CHECK (head_seq > 0),
    head_hash  TEXT NOT NULL,
    records    INTEGER NOT NULL CHECK (records > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE INDEX report_shares_parcel_idx ON report_shares (parcel_id, created_at DESC);

CREATE FUNCTION protect_report_share()
RETURNS TRIGGER AS $$
BEGIN
    IF (NEW.id, NEW.token, NEW.parcel_id, NEW.created_by, NEW.head_seq, NEW.head_hash, NEW.records, NEW.created_at)
       IS DISTINCT FROM
       (OLD.id, OLD.token, OLD.parcel_id, OLD.created_by, OLD.head_seq, OLD.head_hash, OLD.records, OLD.created_at) THEN
        RAISE EXCEPTION 'A report share is fixed when it is made; it can only be revoked.';
    END IF;
    IF OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at THEN
        RAISE EXCEPTION 'A revoked report share stays revoked.';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER report_shares_protect
BEFORE UPDATE ON report_shares
FOR EACH ROW EXECUTE FUNCTION protect_report_share();
