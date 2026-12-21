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
