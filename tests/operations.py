"""Rehearse operations against an isolated Compose project. No external SMTP."""

from pathlib import Path
import json
import os
import secrets
import shutil
import subprocess as sp
import tempfile

from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from directory import certificate

ROOT = Path(__file__).resolve().parents[1]
os.umask(0o077)


def test(folder):
    project = "weremote-check-" + secrets.token_hex(5)
    path = folder / "lab"
    path.mkdir()
    (path / "infrastructure").mkdir()
    certs = path / "test-certs"
    certs.mkdir(mode=0o750)
    certs.chmod(0o750)
    certificate(certs, "server")
    for f in (
        "directory.sh",
        "compose.directory.pem.yaml",
        "infrastructure/directory-init.sql",
        "infrastructure/operations.py",
    ):
        shutil.copy(ROOT / f, path / f)
    compose = (
        (ROOT / "compose.directory.yaml")
        .read_text()
        .replace("context: .", "context: " + json.dumps(str(ROOT)))
    )
    (path / "compose.directory.yaml").write_text(compose)
    image = os.getenv("WEREMOTE_OPS_IMAGE")
    if image:
        sp.run(["docker", "tag", image, project + "-weremote:latest"], check=True)
    env = {
        k: v for k, v in os.environ.items() if not k.startswith(("DIRECTORY_", "COMPOSE_", "DB_"))
    }
    env.update(COMPOSE_PROJECT_NAME=project, XDG_STATE_HOME=str(folder / "state"))
    key = secrets.token_hex(32)
    (path / ".env.directory").write_text(f"""DB_ROOT={secrets.token_hex(32)}
DB_APP={secrets.token_hex(32)}
DIRECTORY_AUTH_KEY={key}
DIRECTORY_TLS_DIR={certs}
DIRECTORY_TLS_GID={os.getgid()}
DIRECTORY_BIND=127.0.0.1
DIRECTORY_PORT=0
DIRECTORY_TURN_PORT=0
DIRECTORY_ADMIN_PORT=0
DIRECTORY_ORIGIN=http://localhost:28788
""")
    identity = folder / "restore.agekey"
    sp.run(["age-keygen", "-o", identity], stderr=sp.DEVNULL, check=True)
    recipient = sp.check_output(["age-keygen", "-y", identity], text=True).strip()
    (path / ".env.ops").write_text(
        f"OPS_RECIPIENT={recipient}\nOPS_BACKUP_DIR={folder}/archives\nOPS_ALERT_EMAIL=ops@example.test\n"
    )

    def execute(*args, expected=0, **kwargs):
        result = sp.run(args, env=env, cwd=path, capture_output=True, text=True, **kwargs)
        if result.returncode != expected:
            raise RuntimeError(f"{args[0]} failed: " + result.stderr[-520:])
        assert key not in result.stdout + result.stderr
        return result.stdout

    def ops(*args, **kw):
        return execute("./directory.sh", *args, **kw)

    base = [
        "docker",
        "compose",
        "--env-file",
        ".env.directory",
        "-f",
        "compose.directory.yaml",
        "-f",
        "compose.directory.pem.yaml",
    ]
    if env.get("WEREMOTE_BUILD_CA"):
        shutil.copy(ROOT / "compose.ca.yaml", path)
        base += ["-f", "compose.ca.yaml"]
    try:
        if image:
            env["OPS_ALERT_EMAIL"] = execute(
                "python3", "infrastructure/operations.py", "signup-recipient"
            ).strip()
            execute(*base, "up", "-d", "--wait", "--no-build")
        else:
            ops("start")
        service = execute(*base, "ps", "-q", "weremote").strip()
        ops_vars = '{{range .Config.Env}}{{if eq (index (split . "_") 0) "OPS"}}{{println .}}{{end}}{{end}}'
        settings = execute("docker", "inspect", "-f", ops_vars, service)
        assert settings.strip() == "OPS_ALERT_EMAIL=ops@example.test"
        print("PASS: only the operator mailbox is passed to the controller")
        nonce = secrets.token_bytes(12)
        encrypted = (
            nonce + AESGCM(bytes.fromhex(key)).encrypt(nonce, b"synthetic-seed", b"owner")
        ).hex()
        execute(
            *base,
            "exec",
            "-T",
            "db",
            "psql",
            "-U",
            "postgres",
            "-d",
            "weremote",
            "-v",
            "ON_ERROR_STOP=1",
            input=f"""
INSERT INTO tenants(slug) VALUES ('alpha');
INSERT INTO admins(id,tenant,owner,login,password,otp,last_step)
VALUES('owner','alpha',true,'demo','',decode('{encrypted}','hex'),0);
INSERT INTO admins(id,tenant,owner,login,password,otp,last_step)
VALUES('second','alpha',false,'support','',NULL,0);
INSERT INTO devices(tenant,id,fingerprint,hostname,android,expires)
SELECT 'alpha',lpad(n::text,32,'0'),convert_to('mixed-'||n,'UTF8'),'PC-'||n,n%2=0,
       now()+interval '1 year' FROM generate_series(1,10) n;
INSERT INTO console_sessions(token_hash,admin_id,method)
VALUES('1','owner','totp'),('2','second','totp');
INSERT INTO trusted_browsers(token_hash,admin_id) VALUES('3','second');
INSERT INTO android_downloads(session_hash,token_hash,expires)
VALUES('2','4',now()+interval '1 hour');
""",
        )
        execute(*base, "restart", "weremote")
        env["OPS_ALERT_EMAIL"] = "ops@example.test"
        execute(*base, "up", "-d", "--wait", "--no-build")
        sql = "SELECT (SELECT count(*) FROM trusted_browsers),(SELECT count(*) FROM android_downloads),admin_id FROM console_sessions"
        assert (
            execute(
                *base,
                "exec",
                "-T",
                "db",
                "psql",
                "-XAt",
                "-U",
                "postgres",
                "-d",
                "weremote",
                "-c",
                sql,
            ).strip()
            == "0|0|owner"
        )
        print(
            "PASS: free upgrade preserves the owner, retires secondary sessions, trusted browsers and APK grants"
        )
        info = json.loads(ops("monitor"))
        assert info["tenants"] == 1 and info["users"] == 2 and info["issues"]
        assert "Contrôleur" not in str(info["issues"])
        audit = ops("audit", expected=1)
        assert "sauvegarde" in audit and "1 organisation(s) sans licence avec comptes" in audit
        assert "1 organisation(s) sans licence avec au moins 10 appareils" in audit
        assert "Destinataire des inscriptions" not in audit
        status = ops("signup-status", input="first@example.test\nALPHA\n")
        assert "déjà utilisé" in status and "first@example.test" not in status
        assert "Exploitation" in ops("dashboard")
        assert "chiffrée" in ops("backup")
        snapshot = next((folder / "archives").glob("*.tar.age"))
        assert snapshot.read_bytes().startswith(b"age-encryption.org/")
        assert key.encode() not in snapshot.read_bytes()
        assert "1 secrets TOTP" in ops("restore-test", snapshot, identity)
        print(
            "PASS: encrypted archive, isolated PostgreSQL restoration and owner TOTP key verification"
        )
        damaged = folder / "bad.age"
        damaged.write_bytes(snapshot.read_bytes()[:-32])
        ops("restore-test", damaged, identity, expected=2)
        assert json.loads(ops("monitor"))["users"] == 2
        print("PASS: incomplete archive refused, private metrics, dashboard and source unchanged")
    finally:
        sp.run(
            [*base, "down", "--volumes"],
            env=env,
            cwd=path,
            check=True,
            stdout=sp.DEVNULL,
            stderr=sp.DEVNULL,
        )
        if image:
            sp.run(["docker", "image", "rm", project + "-weremote:latest"], stdout=sp.DEVNULL)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        test(Path(tmp))
