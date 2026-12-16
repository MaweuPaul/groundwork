CREATE TABLE parcel_access (
    parcel_id uuid REFERENCES parcels ON DELETE CASCADE,
    auditor_id uuid REFERENCES users ON DELETE CASCADE,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (parcel_id, auditor_id)
);
CREATE INDEX parcel_access_auditor ON parcel_access (auditor_id);

CREATE FUNCTION can_read_parcel(pid uuid, viewer uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT FROM parcels WHERE id = pid AND owner_id = viewer)
        OR EXISTS (SELECT FROM parcel_access a JOIN users u ON u.id = a.auditor_id
                   WHERE a.parcel_id = pid AND a.auditor_id = viewer AND u.role = 'auditor')
$$;

CREATE TABLE parcel_claims (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parcel_id uuid NOT NULL REFERENCES parcels ON DELETE CASCADE,
    statement text NOT NULL CHECK (length(trim(statement)) BETWEEN 1 AND 2000),
    head_seq bigint NOT NULL CHECK (head_seq > 0),
    head_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX parcel_claims_parcel ON parcel_claims (parcel_id, created_at);

CREATE TABLE claim_verdicts (
    claim_id uuid REFERENCES parcel_claims ON DELETE CASCADE,
    auditor_id uuid REFERENCES users,
    decision text NOT NULL CHECK (decision IN ('supported','unsupported','inconclusive')),
    reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 2000),
    decided_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (claim_id, auditor_id)
);
