CREATE TABLE IF NOT EXISTS tenants (
  slug text PRIMARY KEY,
  admin_hash bytea UNIQUE NOT NULL
);
CREATE TABLE IF NOT EXISTS invitations (
  token_hash bytea PRIMARY KEY,
  tenant text NOT NULL REFERENCES tenants(slug),
  expires timestamptz NOT NULL DEFAULT (now() + interval '10 minutes')
);
CREATE TABLE IF NOT EXISTS devices (
  tenant text NOT NULL REFERENCES tenants(slug),
  id text NOT NULL,
  fingerprint bytea UNIQUE NOT NULL,
  hostname text NOT NULL,
  registered timestamptz NOT NULL DEFAULT now(),
  expires timestamptz NOT NULL,
  last_seen timestamptz,
  revoked timestamptz,
  PRIMARY KEY (tenant,id)
);
CREATE INDEX IF NOT EXISTS devices_tenant_hostname ON devices(tenant,hostname);

-- One current decision per device. Existing CLI-only profiles stay offline
-- for consent until a user explicitly opens the Windows dialog.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS ready_until timestamptz,
  ADD COLUMN IF NOT EXISTS request_id text,
  ADD COLUMN IF NOT EXISTS decision text,
  ADD COLUMN IF NOT EXISTS pin_hash bytea,
  ADD COLUMN IF NOT EXISTS decision_until timestamptz;

-- Pilot control is separate from the original consent-only test.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS control_capable boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS viewer_hash bytea,
  ADD COLUMN IF NOT EXISTS control_used boolean NOT NULL DEFAULT false;

-- Only the enrolled client can opt in. Each replacement gets a fresh grant.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS password_hash bytea,
  ADD COLUMN IF NOT EXISTS password_grant text,
  ADD COLUMN IF NOT EXISTS password_ready boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS password_next timestamptz,
  ADD COLUMN IF NOT EXISTS password_session boolean NOT NULL DEFAULT false;

-- Shared by the administrators of this tenant, including across browsers.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS alias text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS site text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS team text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS favorite boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS connections (
  tenant text NOT NULL,
  device text NOT NULL,
  request text NOT NULL,
  started timestamptz NOT NULL DEFAULT now(),
  ended timestamptz,
  PRIMARY KEY (tenant, device, request),
  FOREIGN KEY (tenant, device) REFERENCES devices(tenant, id)
);
CREATE INDEX IF NOT EXISTS connections_recent ON connections(tenant,started DESC);
