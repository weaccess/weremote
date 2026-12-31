-- Never transfer a closed account’s authority or an already used offline
-- license to a new registration using the same address or slug.
CREATE TABLE IF NOT EXISTS retired_grants (
  grant_hash bytea PRIMARY KEY,
  revision bigint NOT NULL
);
CREATE TABLE IF NOT EXISTS tenants (
  slug text PRIMARY KEY,
  admin_hash bytea UNIQUE NOT NULL
);
CREATE TABLE IF NOT EXISTS invitations (
  token_hash bytea PRIMARY KEY,
  tenant text NOT NULL REFERENCES tenants(slug),
  expires timestamptz NOT NULL DEFAULT (now() + interval '10 minutes')
);
ALTER TABLE invitations
  ADD COLUMN IF NOT EXISTS alias text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS site text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS team text NOT NULL DEFAULT '';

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

-- A graceful disconnect ends the Windows presence lease immediately, while
-- last_seen remains the timestamp of the last authenticated heartbeat.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS disconnected boolean NOT NULL DEFAULT false;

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
  ADD COLUMN IF NOT EXISTS client_revision text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS android_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS android_code integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS android_pilot boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS alias text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS site text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS team text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS favorite boolean NOT NULL DEFAULT false;

-- Public build metadata only. Seed from the published MSI ProductVersion
-- values for clients enrolled before the console started recording releases.
CREATE TABLE IF NOT EXISTS windows_releases (
  revision text PRIMARY KEY,
  package_version text NOT NULL
);
INSERT INTO windows_releases(revision,package_version) VALUES
  ('e0192826e5d128135045e7b421f95e3fb98fea3a','2.4.20'),
  ('a74a5c2353209e3445864f07128cb233055f40f8','2.4.22'),
  ('4af257b09d670b4d7b656930544129a22c1770ba','2.4.24'),
  ('b2ce2eff0f7ae1b930259b795b19b721062e8289','2.4.27'),
  ('2cce4acf1600582b82bf01397f617ab280c5ee37','2.4.29'),
  ('5903bc9e6a678298d74e844d95b491e1c450e0de','2.4.31'),
  ('d4e666d630dccc790ea567ec6151fb3d63f995f4','2.4.34'),
  ('553da45d8e86a95965a6aa1d05392d1e00584f98','2.4.37'),
  ('d45ca6c8e1712ef9fedf496f4df375584bd0b092','2.4.39'),
  ('9219f1149c2f99fce26c757a7d46b19f66ee1d95','2.4.41'),
  ('6027ced7262c1aff1071379c211710d44cf8145e','2.4.45'),
  ('6400566508c4e333129c1c6064e2202d949da5f2','2.5.49'),
  ('4f8c2f69c5d749c66b614148efd5c0ba7e67f198','2.6.57'),
  ('103104dee00b2505b2bfee44a9664ce0785a971f','2.6.63')
ON CONFLICT DO NOTHING;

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

-- Legacy organization keys no longer authenticate to the console. Keep the
-- previous column for existing databases without issuing any new shared key.
ALTER TABLE tenants ALTER COLUMN admin_hash DROP NOT NULL;
CREATE TABLE IF NOT EXISTS admin_invites (
  token_hash bytea PRIMARY KEY,
  tenant text NOT NULL REFERENCES tenants(slug),
  expires timestamptz NOT NULL DEFAULT (now()+interval '15 minutes')
);
CREATE TABLE IF NOT EXISTS admins (
  id text PRIMARY KEY,
  tenant text NOT NULL REFERENCES tenants(slug),
  login text NOT NULL,
  password bytea NOT NULL,
  otp bytea NOT NULL,
  last_step bigint NOT NULL,
  disabled boolean NOT NULL DEFAULT false,
  UNIQUE (tenant,login)
);
CREATE TABLE IF NOT EXISTS console_sessions (
  token_hash bytea PRIMARY KEY,
  admin_id text NOT NULL REFERENCES admins(id),
  created timestamptz NOT NULL DEFAULT now(),
  expires timestamptz NOT NULL DEFAULT (now()+interval '4 hours'),
  method text NOT NULL CHECK(method IN ('totp','passkey'))
);
CREATE INDEX IF NOT EXISTS session_expiry ON console_sessions(expires);
CREATE TABLE IF NOT EXISTS passkeys (
  id bytea PRIMARY KEY,
  admin_id text NOT NULL REFERENCES admins(id),
  credential bytea NOT NULL
);
CREATE INDEX IF NOT EXISTS passkey_owner ON passkeys(admin_id);
ALTER TABLE devices ADD COLUMN IF NOT EXISTS console_session bytea;
ALTER TABLE connections ADD COLUMN IF NOT EXISTS operator_name text;
ALTER TABLE admins ADD COLUMN IF NOT EXISTS owner boolean NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS active_console_session ON devices(console_session)
 WHERE decision IN ('pending','confirming','approved');

-- Apply logout, expiry cleanup and account revocation to pending requests as
-- well as established relay sessions.
CREATE OR REPLACE FUNCTION cancel_console_requests() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  UPDATE devices SET decision='cancelled',pin_hash=NULL
   WHERE console_session=OLD.token_hash AND decision IN ('pending','confirming','approved');
  RETURN OLD;
END;
$$;
CREATE OR REPLACE TRIGGER session_ended AFTER DELETE ON console_sessions
 FOR EACH ROW EXECUTE FUNCTION cancel_console_requests();

-- Only an address confirmed by email can be used to sign in by email.
-- Historical logins (even those resembling an email) are not trusted.
ALTER TABLE admins ADD COLUMN IF NOT EXISTS email text;
CREATE UNIQUE INDEX IF NOT EXISTS verified_address ON admins (lower(email));
DELETE FROM admin_invites;
CREATE TABLE IF NOT EXISTS email_links (
 token_hash bytea PRIMARY KEY,
 purpose text NOT NULL CHECK (purpose IN ('create','invite','migrate','bootstrap')),
 tenant text NOT NULL,
 email text NOT NULL,
 admin_id text REFERENCES admins(id),
 created timestamptz NOT NULL DEFAULT now(),
 expires timestamptz NOT NULL DEFAULT (now()+interval '30 minutes')
);
-- Extend only outstanding team invitations. Never reactivate an expired link.
UPDATE email_links SET expires='infinity'
 WHERE purpose='invite' AND isfinite(expires) AND expires>statement_timestamp();
CREATE INDEX IF NOT EXISTS email_links_expiry ON email_links(expires);
CREATE UNIQUE INDEX IF NOT EXISTS email_team_invite ON email_links(tenant,email) WHERE purpose='invite';
CREATE TABLE IF NOT EXISTS mail_limits (
 address_hash bytea PRIMARY KEY,
 started timestamptz NOT NULL DEFAULT now(),
 last_sent timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 1
);
-- NULL is used exclusively for verified mailbox-based MFA accounts.
ALTER TABLE admins ALTER COLUMN otp DROP NOT NULL;
ALTER TABLE console_sessions DROP CONSTRAINT IF EXISTS console_sessions_method_check;
ALTER TABLE console_sessions ADD CONSTRAINT console_sessions_method_check CHECK(method IN ('totp','email','email_fallback','passkey','trusted','backup'));
-- A new opt-in must not revive an earlier email challenge.
ALTER TABLE admins
 ADD COLUMN IF NOT EXISTS email_fallback_since timestamptz,
 ADD COLUMN IF NOT EXISTS full_name text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'admin' CHECK(role IN ('admin','technician')),
 ADD COLUMN IF NOT EXISTS scope_site text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS scope_team text NOT NULL DEFAULT '';
ALTER TABLE email_links
 ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'admin' CHECK(role IN ('admin','technician')),
 ADD COLUMN IF NOT EXISTS scope_site text NOT NULL DEFAULT '',
 ADD COLUMN IF NOT EXISTS scope_team text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS trusted_browsers(
 token_hash bytea PRIMARY KEY,
 admin_id text NOT NULL REFERENCES admins(id),
 expires timestamptz NOT NULL DEFAULT (now()+interval '7 days')
);
CREATE INDEX IF NOT EXISTS trusted_admin ON trusted_browsers(admin_id);

-- A notification exists only if the invited account was committed. There is
-- one event per member, independent of SMTP availability or browser retries.
ALTER TABLE admins ADD COLUMN IF NOT EXISTS locale text NOT NULL DEFAULT 'fr';
CREATE TABLE IF NOT EXISTS member_notices (
 member_id text PRIMARY KEY REFERENCES admins(id),
 role text NOT NULL,
 activated timestamptz NOT NULL DEFAULT now(),
 due timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS member_notices_due ON member_notices(due);

-- A consumed or failed activation link must not erase the operator's notice.
-- Do not retain the link, its hash, or the operator's address in this queue.
CREATE TABLE IF NOT EXISTS signup_notices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 kind text NOT NULL CHECK (kind IN ('requested','activated')),
 tenant text NOT NULL,
 email text NOT NULL,
 recipient_hash bytea NOT NULL,
 created timestamptz NOT NULL DEFAULT now(),
 due timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS signup_notices_due ON signup_notices(recipient_hash,due,id);

-- A pending enrollment notice must not outlive a permanent device or organization deletion.
CREATE TABLE IF NOT EXISTS device_notices (
 tenant text NOT NULL,
 device text NOT NULL,
 label text NOT NULL,
 recipient_hash bytea NOT NULL,
 created timestamptz NOT NULL DEFAULT now(),
 due timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0,
 PRIMARY KEY (tenant, device),
 FOREIGN KEY (tenant, device) REFERENCES devices(tenant, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS device_notices_due ON device_notices(recipient_hash,due);

-- Revocation and deletion can happen back-to-back. Keep only the details
-- needed for these messages, independently of the records being removed.
CREATE TABLE IF NOT EXISTS removal_notices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 kind text NOT NULL CHECK (kind IN ('revoked','deleted','closed')),
 tenant text NOT NULL,
 label text NOT NULL,
 android boolean NOT NULL,
 recipient_hash bytea NOT NULL,
 created timestamptz NOT NULL DEFAULT now(),
 due timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS removal_notices_due ON removal_notices(recipient_hash,due,id);

-- Separate namespaces prevent recovery links from activating an account.
CREATE TABLE IF NOT EXISTS password_resets (
 admin_id text PRIMARY KEY REFERENCES admins(id) ON DELETE CASCADE,
 token_hash bytea UNIQUE NOT NULL,
 expires timestamptz NOT NULL DEFAULT (now()+interval '15 minutes')
);
CREATE TABLE IF NOT EXISTS backup_codes (
 admin_id text NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
 code_hash bytea NOT NULL,
 PRIMARY KEY(admin_id,code_hash)
);
CREATE TABLE IF NOT EXISTS signin_limits (
 bucket bytea PRIMARY KEY,
 attempts integer NOT NULL DEFAULT 1,
 expires timestamptz NOT NULL DEFAULT (now()+interval '15 minutes')
);
CREATE INDEX IF NOT EXISTS signin_limit_expiry ON signin_limits(expires);
CREATE TABLE IF NOT EXISTS security_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 admin_id text NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
 event text NOT NULL,
 ip inet,
 occurred timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS account_events ON security_events(admin_id,id DESC);
CREATE INDEX IF NOT EXISTS event_expiry ON security_events(occurred);

-- A normal invitation can never be promoted to a locked-session identity.
ALTER TABLE invitations ADD COLUMN IF NOT EXISTS locked_access boolean NOT NULL DEFAULT false;
ALTER TABLE devices ADD COLUMN IF NOT EXISTS locked_access boolean NOT NULL DEFAULT false;

-- One user enrollment owns the lease. The service only has a second
-- fingerprint, and cannot create, renew or change the device password.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS service_fp bytea,
  ADD COLUMN IF NOT EXISTS lock_logon text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS lock_instance text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS screen_locked boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS lock_until timestamptz,
  ADD COLUMN IF NOT EXISTS lock_phase text NOT NULL DEFAULT ''
    CHECK (lock_phase IN ('','screen','switching','desktop'));

-- A registered phone is a device in the same inventory, but never a Windows
-- control endpoint. Both ephemeral keys are public and useless after a call.
ALTER TABLE devices
 ADD COLUMN IF NOT EXISTS android boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS android_key bytea,
 ADD COLUMN IF NOT EXISTS android_peer bytea;
CREATE TABLE IF NOT EXISTS android_invitations (
 device_id text NOT NULL UNIQUE,
 token_hash bytea PRIMARY KEY,
 tenant text NOT NULL REFERENCES tenants(slug),
 creator text NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
 session_hash bytea NOT NULL REFERENCES console_sessions(token_hash) ON DELETE CASCADE,
 alias text NOT NULL, site text NOT NULL, team text NOT NULL,
 expires timestamptz NOT NULL DEFAULT (now()+interval '10 minutes')
);
CREATE INDEX IF NOT EXISTS android_invitation_expiry ON android_invitations (expires);

-- Only one APK link per console session. It does not enroll a phone or grant access.
CREATE TABLE IF NOT EXISTS android_downloads (
 session_hash bytea PRIMARY KEY REFERENCES console_sessions(token_hash) ON DELETE CASCADE,
 token_hash bytea UNIQUE NOT NULL,
 expires timestamptz NOT NULL,
 remaining smallint NOT NULL DEFAULT 4 CHECK (remaining BETWEEN 0 AND 4)
);

-- An empty list leaves the deployment's own access restrictions in place.
-- Keep the revision with the tenant so concurrent editors cannot overwrite one another.
ALTER TABLE tenants
  ADD COLUMN IF NOT EXISTS console_networks text[] NOT NULL DEFAULT '{}' CHECK (cardinality(console_networks)<=64),
  ADD COLUMN IF NOT EXISTS network_version bigint NOT NULL DEFAULT 0;

-- Signed entitlement only. The signing key is never deployed here.
ALTER TABLE tenants
  ADD COLUMN IF NOT EXISTS session_license text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS license_revision bigint NOT NULL DEFAULT 0;

-- Permanent device enrollment. Keep old expired, revoked and retired lock
-- records disabled. No changes to invitations, sessions or consent leases.
ALTER TABLE devices ALTER COLUMN expires SET DEFAULT 'infinity';
UPDATE devices SET expires='infinity'
 WHERE revoked IS NULL AND NOT locked_access AND isfinite(expires) AND expires>statement_timestamp();

-- PostgreSQL delivers NOTIFY only after commit. Route by visibility scope,
-- never by client-supplied subscriptions. Ignore routine lease extensions.
CREATE OR REPLACE FUNCTION notify_inventory() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP='UPDATE' AND
    ROW(OLD.tenant,OLD.site,OLD.team,OLD.locked_access,OLD.alias,OLD.favorite,OLD.revoked,OLD.expires,
        OLD.android_version,OLD.android_code,OLD.android_pilot,
        OLD.client_revision,OLD.control_capable,OLD.password_ready,OLD.screen_locked,OLD.service_fp IS NOT NULL,
        OLD.lock_phase,OLD.request_id,OLD.decision,OLD.android_key,
        coalesce(OLD.lock_until>now(),false),coalesce(OLD.ready_until>now(),false),
        coalesce(NOT OLD.disconnected AND OLD.last_seen>now()-interval '45 seconds',false))
    IS NOT DISTINCT FROM
    ROW(NEW.tenant,NEW.site,NEW.team,NEW.locked_access,NEW.alias,NEW.favorite,NEW.revoked,NEW.expires,
        NEW.android_version,NEW.android_code,NEW.android_pilot,
        NEW.client_revision,NEW.control_capable,NEW.password_ready,NEW.screen_locked,NEW.service_fp IS NOT NULL,
        NEW.lock_phase,NEW.request_id,NEW.decision,NEW.android_key,
        coalesce(NEW.lock_until>now(),false),coalesce(NEW.ready_until>now(),false),
        coalesce(NOT NEW.disconnected AND NEW.last_seen>now()-interval '45 seconds',false))
  THEN RETURN NULL;
  END IF;
  -- A move must also remove the device from its previous site or group.
  IF TG_OP<>'INSERT' AND NOT OLD.locked_access AND
    (TG_OP='DELETE' OR NEW.locked_access OR
     (OLD.tenant,OLD.site,OLD.team) IS DISTINCT FROM (NEW.tenant,NEW.site,NEW.team)) THEN
    PERFORM pg_notify('weremote_inventory', json_build_array(OLD.tenant,OLD.site,OLD.team)::text);
  END IF;
  IF TG_OP<>'DELETE' AND NOT NEW.locked_access THEN
    PERFORM pg_notify('weremote_inventory', json_build_array(NEW.tenant,NEW.site,NEW.team)::text);
  END IF;
  RETURN NULL;
END;
$$;
CREATE OR REPLACE TRIGGER inventory_changed AFTER INSERT OR UPDATE OR DELETE ON devices
 FOR EACH ROW EXECUTE FUNCTION notify_inventory();
