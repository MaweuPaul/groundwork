-- ============================================================
-- Demo sandboxes
--
-- "Try the demo" creates a private account for each visitor,
-- seeded with copies of the template account's parcels, that
-- lives for an hour. purge_expired_demo_accounts() then deletes
-- it and everything in it, sealed records included.
--
-- Sealed records are otherwise never deletable. The exception is
-- narrow: a delete gets through only inside the purge function
-- (which sets groundwork.purging_demo for its own transaction)
-- AND only when the record's parcel belongs to a sandbox whose
-- hour is up. Every other delete is refused as before, and a
-- real account can never become a sandbox, because demo_expires_at
-- can only be set when the account is created.
-- ============================================================

ALTER TABLE users ADD COLUMN demo_expires_at TIMESTAMPTZ;

CREATE INDEX users_demo_expires_at_idx ON users (demo_expires_at) WHERE demo_expires_at IS NOT NULL;

CREATE FUNCTION protect_demo_expiry()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.demo_expires_at IS DISTINCT FROM OLD.demo_expires_at THEN
        RAISE EXCEPTION 'demo_expires_at is set when a sandbox is created and never changes.';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER users_protect_demo_expiry
BEFORE UPDATE ON users
FOR EACH ROW EXECUTE FUNCTION protect_demo_expiry();


-- True only inside purge_expired_demo_accounts, for a parcel owned by an expired sandbox.
CREATE FUNCTION demo_purge_allowed(p_parcel_id UUID)
RETURNS BOOLEAN AS $$
    SELECT current_setting('groundwork.purging_demo', true) = 'on'
       AND EXISTS (
           SELECT 1
           FROM parcels p
           JOIN users u ON u.id = p.owner_id
           WHERE p.id = p_parcel_id
             AND u.demo_expires_at IS NOT NULL
             AND u.demo_expires_at <= now()
       );
$$ LANGUAGE sql STABLE;


CREATE OR REPLACE FUNCTION protect_completed_snapshot()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status = 'completed' AND NOT demo_purge_allowed(OLD.parcel_id) THEN
            RAISE EXCEPTION
                'Completed snapshots cannot be deleted.';
        END IF;

        RETURN OLD;
    END IF;

    IF OLD.status = 'completed'
       AND NEW.status IS DISTINCT FROM OLD.status
    THEN
        RAISE EXCEPTION
            'Completed snapshots cannot return to another status.';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;


CREATE OR REPLACE FUNCTION protect_completed_snapshot_children()
RETURNS TRIGGER AS $$
DECLARE
    related_snapshot_id UUID;
    related_snapshot_status snapshot_status;
    related_parcel_id UUID;
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        SELECT status, parcel_id
        INTO related_snapshot_status, related_parcel_id
        FROM snapshots
        WHERE id = OLD.snapshot_id;

        IF related_snapshot_status = 'completed'
           AND NOT (TG_OP = 'DELETE' AND demo_purge_allowed(related_parcel_id))
        THEN
            RAISE EXCEPTION
                'Records belonging to a completed snapshot cannot be changed.';
        END IF;
    END IF;

    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        related_snapshot_id := NEW.snapshot_id;

        SELECT status
        INTO related_snapshot_status
        FROM snapshots
        WHERE id = related_snapshot_id;

        IF related_snapshot_status = 'completed' THEN
            RAISE EXCEPTION
                'Records cannot be added to a completed snapshot.';
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;


CREATE OR REPLACE FUNCTION freeze_sealed_series()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.record_hash IS NOT NULL
       AND NOT (TG_OP = 'DELETE' AND demo_purge_allowed(OLD.parcel_id))
    THEN
        RAISE EXCEPTION 'Sealed series cannot be changed.';
    END IF;
    -- A BEFORE DELETE trigger that returns NULL silently cancels the delete.
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$ LANGUAGE plpgsql;


CREATE OR REPLACE FUNCTION freeze_sealed_group()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.record_hash IS NOT NULL
       AND NOT (TG_OP = 'DELETE' AND demo_purge_allowed(OLD.parcel_id))
    THEN
        RAISE EXCEPTION 'Sealed groups cannot be changed.';
    END IF;
    -- A BEFORE DELETE trigger that returns NULL silently cancels the delete.
    RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END;
$$ LANGUAGE plpgsql;


-- ============================================================
-- purge_expired_demo_accounts: deletes every sandbox whose hour
-- is up, with all its records, and returns how many went. A
-- sandbox with a snapshot the worker is computing right now waits
-- for the next run; its queued jobs are locked first, so the
-- worker can't claim one mid-purge.
-- ============================================================
CREATE FUNCTION purge_expired_demo_accounts()
RETURNS INTEGER AS $$
DECLARE
    expired UUID[];
    doomed  UUID[];
BEGIN
    PERFORM set_config('groundwork.purging_demo', 'on', true);

    PERFORM 1
    FROM snapshot_jobs j
    JOIN snapshots s ON s.id = j.snapshot_id
    JOIN parcels p ON p.id = s.parcel_id
    JOIN users u ON u.id = p.owner_id
    WHERE u.demo_expires_at <= now()
    FOR UPDATE OF j;

    SELECT coalesce(array_agg(u.id), '{}')
    INTO expired
    FROM users u
    WHERE u.demo_expires_at <= now()
      AND NOT EXISTS (
          SELECT 1 FROM snapshots s JOIN parcels p ON p.id = s.parcel_id
          WHERE p.owner_id = u.id AND s.status = 'processing'
      );

    IF cardinality(expired) > 0 THEN
        SELECT coalesce(array_agg(s.id), '{}')
        INTO doomed
        FROM snapshots s JOIN parcels p ON p.id = s.parcel_id
        WHERE p.owner_id = ANY (expired);

        DELETE FROM artifacts       WHERE snapshot_id = ANY (doomed);
        DELETE FROM imagery_sources WHERE snapshot_id = ANY (doomed);
        DELETE FROM measurements    WHERE snapshot_id = ANY (doomed);
        DELETE FROM snapshot_flags  WHERE snapshot_id = ANY (doomed);
        DELETE FROM snapshot_jobs   WHERE snapshot_id = ANY (doomed);
        DELETE FROM snapshots       WHERE id = ANY (doomed);

        DELETE FROM snapshot_series    WHERE parcel_id IN (SELECT id FROM parcels WHERE owner_id = ANY (expired));
        DELETE FROM snapshot_groups    WHERE parcel_id IN (SELECT id FROM parcels WHERE owner_id = ANY (expired));
        DELETE FROM parcel_chain_heads WHERE parcel_id IN (SELECT id FROM parcels WHERE owner_id = ANY (expired));
        DELETE FROM parcels            WHERE owner_id = ANY (expired);
        DELETE FROM users              WHERE id = ANY (expired);
    END IF;

    PERFORM set_config('groundwork.purging_demo', '', true);
    RETURN cardinality(expired);
END;
$$ LANGUAGE plpgsql;
