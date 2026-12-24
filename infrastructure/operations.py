"""Private host-side operations. Compose JSON is received on stdin, never logged."""

import socket
import datetime as dt
import fcntl
import html
import json
import os
from pathlib import Path
import platform
import re
import secrets
import shutil
import smtplib
import ssl
import subprocess as sp
import sys
import tarfile
import tempfile
import time
from email.message import EmailMessage
from email.utils import formatdate, make_msgid
from urllib.parse import urlsplit


class OpsError(Exception):
    """Only explicitly curated messages may be printed by a scheduled job."""


def run(*args, timeout=30, **kw):
    return sp.run(
        args, check=True, timeout=timeout, stderr=sp.DEVNULL, stdout=kw.pop("stdout", sp.PIPE), **kw
    ).stdout


def container(service, required=True):
    ids = (
        run(
            "docker",
            "ps",
            "-q",
            "--filter",
            "label=com.docker.compose.project=" + project,
            "--filter",
            "label=com.docker.compose.service=" + service,
            "--filter",
            "label=com.docker.compose.oneoff=False",
        )
        .decode()
        .split()
    )
    if len(ids) != 1:
        if not ids and not required:
            return None
        raise OpsError("Conteneur introuvable ou ambigu pour " + service)
    return ids[0]


def options():
    path = Path(".env.ops")
    if not path.exists():
        return {}
    if path.stat().st_mode & 0o077:
        raise OpsError("Protéger .env.ops avec chmod 600")
    values = {}
    for line in path.read_text().splitlines():
        if line.strip() and not line.startswith("#"):
            k, v = line.split("=", 1)
            if (
                k
                not in (
                    "OPS_RECIPIENT",
                    "OPS_BACKUP_DIR",
                    "OPS_KEEP_DAYS",
                    "OPS_REMOTE",
                    "OPS_ALERT_EMAIL",
                )
                or k in values
            ):
                raise OpsError("Paramètre .env.ops inconnu ou en double")
            values[k] = v.strip()
    return values


def archive_dir():
    folder = Path(ops.get("OPS_BACKUP_DIR") or state / "backups")
    if not folder.is_absolute() or folder.resolve().is_relative_to(Path.cwd()):
        raise OpsError("Choisir un chemin de sauvegarde absolu hors dépôt")
    return folder


def archives():
    return sorted(
        p
        for p in archive_dir().glob("weremote-*.tar.age")
        if re.fullmatch(r"weremote-[0-9]{8}T[0-9]{6}Z-[a-f0-9]{8}\.tar\.age", p.name)
        and p.is_file()
        and not p.is_symlink()
        and p.stat().st_size
    )


def dump_database(output):
    local = container("db", False)
    database = urlsplit(env["DIRECTORY_DATABASE"])
    args = ["pg_dump", "--no-owner", "--no-acl", "--format=custom", "-d", "weremote"]
    if database.hostname == "db" and local:
        run("docker", "exec", local, *args, "-U", "postgres", stdout=output, timeout=3600)
    elif database.hostname != "db" and "sslmode=verify-full" in database.query:
        ca = next(
            v["source"] for v in service["volumes"] if v["target"] == "/etc/weremote/db-ca.pem"
        )
        run(
            "docker",
            "run",
            "--rm",
            "--env",
            "PGPASSWORD",
            "--env",
            "PGSSLMODE=verify-full",
            "--env",
            "PGSSLROOTCERT=/ca.pem",
            "-v",
            ca + ":/ca.pem:ro",
            "postgres:17-alpine",
            *args,
            "-h",
            database.hostname,
            "-p",
            str(database.port),
            "-U",
            "directory",
            env=dict(os.environ, PGPASSWORD=database.password),
            stdout=output,
            timeout=3600
        )
    else:
        raise OpsError("Base absente ou connexion PostgreSQL non vérifiée")


def backup():
    recipient = ops.get("OPS_RECIPIENT", "")
    keep = int(ops.get("OPS_KEEP_DAYS", "14"))
    if not re.fullmatch("age1[a-z0-9]{58}", recipient) or not 1 <= keep <= 3650:
        raise OpsError("Vérifier le destinataire age et la rétention")
    folder = archive_dir()
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    if folder.is_symlink() or folder.stat().st_mode & 0o077:
        raise OpsError("Répertoire de sauvegarde privé requis (700)")
    cid = container("weremote")
    name = (
        dt.datetime.now(dt.timezone.utc).strftime("weremote-%Y%m%dT%H%M%SZ-")
        + secrets.token_hex(4)
        + ".tar.age"
    )
    target = folder / name
    # Stage a consistent custom-format database dump in a private temporary
    # directory. Only an authenticated age ciphertext is published or copied.
    with tempfile.TemporaryDirectory(prefix="wr-snapshot-") as tmp, tempfile.TemporaryDirectory(
        dir=folder
    ) as dest:
        root = Path(tmp)
        shutil.copyfile(".env.directory", root / ".env.directory")
        runtime = json.loads(run("docker", "inspect", cid))[0]
        running = dict(v.split("=", 1) for v in runtime["Config"]["Env"] if "=" in v)
        if not env.get("DIRECTORY_AUTH_KEY") or any(
            running.get(k) != env.get(k)
            for k in (
                "DIRECTORY_AUTH_KEY",
                "DIRECTORY_DATABASE",
                "DIRECTORY_FIREBASE_DIR",
                "DIRECTORY_USE_PEM",
            )
        ):
            raise OpsError("La base ou les secrets diffèrent du conteneur actif")
        if not re.search(
            r"^DIRECTORY_AUTH_KEY=" + re.escape(env["DIRECTORY_AUTH_KEY"]) + "$",
            (root / ".env.directory").read_text(),
            re.M,
        ):
            raise OpsError("La clé TOTP doit être persistée dans .env.directory")
        with (root / "database.dump").open("xb") as f:
            dump_database(f)
        if (root / "database.dump").stat().st_size < 1024:
            raise OpsError("Sauvegarde PostgreSQL vide")
        tls = root / "tls"
        tls.mkdir()

        def copy(src, dst):
            run("docker", "cp", "-L", cid + ":" + src, str(dst))

        if env.get("DIRECTORY_USE_PEM") == "true":
            for key in ("server.crt", "server.key"):
                copy("/data/" + key, tls / key)
        else:
            copy("/data/acme", tls)
        if env.get("DIRECTORY_FIREBASE_DIR"):
            (root / "firebase").mkdir()
            for key in ("google-services.json", "service-account.json"):
                copy("/run/weremote-firebase/" + key, root / "firebase" / key)
        if "sslmode=verify-full" in env["DIRECTORY_DATABASE"]:
            copy("/etc/weremote/db-ca.pem", root / "postgres-ca.pem")
        with sp.Popen(
            ["age", "-r", recipient, "-o", dest + "/backup.age"], stdin=sp.PIPE, stderr=sp.DEVNULL
        ) as enc:
            with enc.stdin, tarfile.open(fileobj=enc.stdin, mode="w|") as tar:
                for item in root.iterdir():
                    tar.add(item, arcname=item.name)
            if enc.wait(timeout=120):
                raise OpsError("Chiffrement interrompu")
        with open(dest + "/backup.age", "rb") as f:
            os.fsync(f.fileno())
        os.replace(dest + "/backup.age", target)
    remote = ops.get("OPS_REMOTE")
    if remote:
        if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*:[\w/.-]+", remote):
            raise OpsError("Destination rclone incorrecte")
        run(
            "rclone",
            "copyto",
            "--immutable",
            str(target),
            remote.rstrip("/") + "/" + name,
            timeout=3600,
        )
    atomic_state("last-backup", {"name": name, "remote": remote or ""})
    # Never prune on encryption or off-site failure. Always keep two snapshots.
    for old in archives()[:-2]:
        if time.time() - old.stat().st_mtime > keep * 86400:
            old.unlink()
    print("Sauvegarde chiffrée terminée ·", target)


def extract(archive, identity, folder):
    if not identity.is_file() or identity.stat().st_mode & 0o077:
        raise OpsError("La clé age doit être privée (600)")
    # Decrypt entirely and check age's exit status before accepting any member.
    with tempfile.TemporaryFile() as raw:
        run(
            "age",
            "-d",
            "-i",
            str(identity.resolve()),
            str(archive.resolve()),
            stdout=raw,
            timeout=3600,
        )
        raw.seek(0)
        with tarfile.open(fileobj=raw, mode="r:") as tar:
            for m in tar:
                if (
                    not (m.isfile() or m.isdir())
                    or Path(m.name).is_absolute()
                    or ".." in Path(m.name).parts
                ):
                    raise OpsError("Contenu de sauvegarde refusé")
            tar.extractall(folder, filter="data")
    for f in (".env.directory", "database.dump", "tls"):
        if not (folder / f).exists():
            raise OpsError("Archive incomplète")


def restore_test(archive, identity):
    image = (
        run("docker", "inspect", "--format", "{{.Image}}", container("weremote")).decode().strip()
    )
    with tempfile.TemporaryDirectory(prefix="wr-restore-") as tmp:
        folder = Path(tmp)
        extract(archive, identity, folder)
        key = re.findall(
            "^DIRECTORY_AUTH_KEY=([0-9A-Fa-f]{64})$", (folder / ".env.directory").read_text(), re.M
        )
        if len(key) != 1:
            raise OpsError("Clé TOTP absente ou ambiguë")
        name = "weremote-check-" + secrets.token_hex(8)
        password = secrets.token_hex(32)
        run(
            "docker",
            "run",
            "--detach",
            "--network",
            "none",
            "--name",
            name,
            "-e",
            "POSTGRES_PASSWORD",
            "-e",
            "POSTGRES_DB=weremote",
            "postgres:17-alpine",
            env=dict(os.environ, POSTGRES_PASSWORD=password),
            timeout=120,
        )
        try:
            for _ in range(60):
                if not sp.run(
                    ["docker", "exec", name, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"],
                    stdout=sp.DEVNULL,
                    stderr=sp.DEVNULL,
                    timeout=10,
                ).returncode:
                    break
                time.sleep(1)
            else:
                raise OpsError("PostgreSQL de test indisponible")
            run(
                "docker",
                "exec",
                name,
                "psql",
                "-U",
                "postgres",
                "-d",
                "weremote",
                "-v",
                "ON_ERROR_STOP=1",
                "-c",
                "CREATE ROLE directory; GRANT USAGE,CREATE ON SCHEMA public TO directory;",
            )
            with (folder / "database.dump").open("rb") as dump:
                run(
                    "docker",
                    "exec",
                    "-i",
                    name,
                    "pg_restore",
                    "-U",
                    "postgres",
                    "-d",
                    "weremote",
                    "-e",
                    "--no-owner",
                    "--no-privileges",
                    "--role=directory",
                    stdin=dump,
                    timeout=3600,
                )
            output = run(
                "docker",
                "run",
                "--rm",
                "--network",
                "container:" + name,
                "--read-only",
                "--cap-drop=ALL",
                "-e",
                "DIRECTORY_DATABASE",
                "-e",
                "DIRECTORY_AUTH_KEY",
                image,
                "verify-restore",
                timeout=60,
                env=dict(
                    os.environ,
                    DIRECTORY_AUTH_KEY=key[0],
                    DIRECTORY_DATABASE="postgres://postgres:"
                    + password
                    + "@127.0.0.1/weremote?sslmode=disable",
                ),
            )
            print(output.decode().strip())
        finally:
            run("docker", "rm", "-fv", name)


def atomic_state(key, data):
    tmp = state / (key + "-" + secrets.token_hex(4))
    tmp.write_text(json.dumps(data))
    tmp.replace(state / key)


def previous(key):
    path = state / key
    return json.loads(path.read_text()) if path.exists() else {}


def system_info():
    release = platform.freedesktop_os_release()
    disk = shutil.disk_usage(".")
    with open("/proc/meminfo") as f:
        mem = {k: int(v.split()[0]) for k, v in (line.split(":", 1) for line in f)}
    return {
        "system": release.get("PRETTY_NAME", "Linux"),
        "kernel": platform.release(),
        "cpu": os.cpu_count() or 1,
        "load": round(os.getloadavg()[0], 2),
        "memory_pct": round(100 * (1 - mem["MemAvailable"] / mem["MemTotal"])),
        "disk_pct": round(100 * disk.used / disk.total),
        "free_gib": round(disk.free / 2**30, 1),
        "reboot": Path("/run/reboot-required").exists(),
    }


def audit():
    info = system_info()
    print("Hôte ·", info["system"], "· noyau", info["kernel"])
    print(
        "Ressources ·",
        info["cpu"],
        "vCPU · mémoire utilisée",
        info["memory_pct"],
        "% · disque libre",
        info["free_gib"],
        "Gio",
    )
    print(
        "Docker ·",
        run("docker", "version", "--format", "{{.Server.Version}}").decode().strip(),
        "· Compose",
        run("docker", "compose", "version", "--short").decode().strip(),
    )
    problems = []
    if "Ubuntu 25.04" in info["system"]:
        problems.append("Ubuntu 25.04 hors support, migrer vers une LTS maintenue")
    if "Ubuntu 25.04" not in info["system"] and "LTS" not in info["system"]:
        problems.append("Vérifier le cycle de maintenance de la distribution")
    if info["reboot"]:
        problems.append("Redémarrage système en attente")
    if info["disk_pct"] >= 85:
        problems.append("Espace libre insuffisant")
    if Path(".env.directory").stat().st_mode & 0o077:
        problems.append("Protéger .env.directory avec chmod 600")
    cid = container("weremote", False)
    if not cid:
        problems.append("Contrôleur indisponible")
    db = container("db", False)
    # This query also works before deploying the new controller. Never
    # print an organization, user identifier, email address or credential.
    if urlsplit(env["DIRECTORY_DATABASE"]).hostname == "db" and db:
        try:
            result = (
                run(
                    "docker",
                    "exec",
                    db,
                    "psql",
                    "-XAt",
                    "-v",
                    "ON_ERROR_STOP=1",
                    "-U",
                    "postgres",
                    "-d",
                    "weremote",
                    "-c",
                    """SELECT
                count(*) FILTER(WHERE owners <> 1),
                count(*) FILTER(WHERE members > 0 AND session_license = ''),
                count(*) FILTER(WHERE session_license = '' AND
                    (SELECT count(*) FROM devices d WHERE d.tenant=counts.slug
                     AND NOT d.locked_access AND d.revoked IS NULL AND d.expires>now()) >= 10)
                FROM (SELECT t.slug,t.session_license,
                count(a.id) FILTER(WHERE a.owner) owners,
                count(a.id) FILTER(WHERE NOT a.owner) members
                FROM tenants t LEFT JOIN admins a ON a.tenant=t.slug AND NOT a.disabled
                GROUP BY t.slug) counts""",
                )
                .decode()
                .strip()
            )
            owners, affected, full = map(int, result.split("|"))
            if owners:
                problems.append("Au moins une organisation sans propriétaire unique actif")
            if affected:
                print(
                    "Impact ·",
                    affected,
                    "organisation(s) sans licence avec comptes secondaires. Seul le propriétaire pourra se connecter.",
                )
            if full:
                print(
                    "Impact ·",
                    full,
                    "organisation(s) sans licence avec au moins 10 appareils. Nouvelles inscriptions bloquées, appareils existants conservés.",
                )
        except (ValueError, sp.SubprocessError):
            problems.append(
                "Vérifier manuellement les propriétaires et les licences avant mise à jour"
            )
    else:
        problems.append(
            "Contrôler les propriétaires et les licences sur la base externe ou indisponible"
        )
    for role, ident in [("weremote", cid), ("db", db)]:
        if not ident:
            continue
        data = json.loads(run("docker", "inspect", ident))[0]
        if data["State"].get("Health", {}).get("Status") != "healthy":
            problems.append(role + " en mauvaise santé")
        ports = data["NetworkSettings"]["Ports"]
        for internal, bindings in ports.items():
            for bind in bindings or []:
                local = bind["HostIp"] in ("127.0.0.1", "::1")
                print(
                    role, internal, "→", bind["HostPort"], "local" if local else "interface réseau"
                )
                if not local and (internal != "8443/tcp" or role != "weremote"):
                    problems.append("Port à rendre privé · " + internal)
        if role == "weremote":
            current = dict(v.split("=", 1) for v in data["Config"]["Env"] if "=" in v)
            if current.get("OPS_ALERT_EMAIL", "") != ops.get("OPS_ALERT_EMAIL", ""):
                problems.append(
                    "Destinataire des inscriptions à actualiser avec ./directory.sh start"
                )
            for k in (
                "DIRECTORY_ACCESS_MODE",
                "DIRECTORY_SIGNUP",
                "DIRECTORY_SIGNUP_INVITER",
                "DIRECTORY_RELAY_HOST",
                "DIRECTORY_ALLOWED_CIDRS",
                "DIRECTORY_ORIGIN",
                "DIRECTORY_AUTH_KEY",
            ):
                if current.get(k, "") != env.get(k, ""):
                    problems.append("Configuration différente du conteneur · " + k)
            if data["HostConfig"]["Privileged"] or not data["HostConfig"]["ReadonlyRootfs"]:
                problems.append("Vérifier le confinement Docker")
    if cid:
        try:
            stats = json.loads(run("docker", "exec", cid, "/directory", "metrics", timeout=10))
            if (
                stats.get("owner_anomalies")
                and "Au moins une organisation sans propriétaire unique actif" not in problems
            ):
                problems.append("Au moins une organisation sans propriétaire unique actif")
        except (ValueError, sp.SubprocessError):
            problems.append("Statistiques privées indisponibles, vérifier la version en cours")
    if env.get("DIRECTORY_TRUST_BROWSER") == "true":
        problems.append("Désactiver les navigateurs de confiance avant le mode public")
    if not env.get("DIRECTORY_RELAY_HOST") or not env.get("DIRECTORY_ORIGIN", "").startswith(
        "https://"
    ):
        problems.append("Configurer le port HTTPS partagé")
    if env.get("DIRECTORY_RELAY_HOST"):
        public = env.get("DIRECTORY_ACCESS_MODE") == "public"
        if public == bool(env.get("DIRECTORY_ALLOWED_CIDRS")):
            problems.append("Vérifier le mode d’accès et la liste des réseaux du port partagé")
        if public and not env.get("DIRECTORY_TURNSTILE_SITE_KEY"):
            problems.append("Défi Turnstile de connexion désactivé")
    if env.get("DIRECTORY_SIGNUP") == "open" and not all(
        env.get(k) for k in ("DIRECTORY_TURNSTILE_SITE_KEY", "DIRECTORY_TURNSTILE_SECRET")
    ):
        problems.append("Clés Turnstile manquantes")
    print(
        "Configuration prévue ·",
        env.get("DIRECTORY_ACCESS_MODE", "restricted"),
        "· inscriptions",
        env.get("DIRECTORY_SIGNUP") or "par défaut",
    )
    if not shutil.which("age") or not ops.get("OPS_RECIPIENT"):
        problems.append("Chiffrement des sauvegardes à configurer")
    if not archives():
        problems.append("Aucune sauvegarde locale détectée")
    if not ops.get("OPS_REMOTE"):
        problems.append("Vérifier la copie hors site")
    if not ops.get("OPS_ALERT_EMAIL"):
        problems.append("Adresse des alertes absente")
    for issue in problems:
        print("À traiter ·", issue)
    print(
        "Vérifier séparément le support de l’OS, les mises à jour, les règles du pare-feu, les certificats publics et la restauration."
    )
    return int(bool(problems))


def certificates():
    # The host can check all three public SNI names without a user account.
    # Do not assume that the host itself is on a restricted pilot allow list.
    port = urlsplit(env["DIRECTORY_ORIGIN"]).port or 443
    hosts = [
        urlsplit(env["DIRECTORY_ORIGIN"]).hostname,
        env["DIRECTORY_HOST"],
        env["DIRECTORY_RELAY_HOST"],
    ]
    ctx = ssl.create_default_context()
    ttl = []
    for host in hosts:
        with socket.create_connection((host, port), timeout=4) as raw:
            with ctx.wrap_socket(raw, server_hostname=host) as conn:
                ttl.append(ssl.cert_time_to_seconds(conn.getpeercert()["notAfter"]))
    return int((min(ttl) - time.time()) // 86400)


def collect():
    data = system_info()
    data["at"] = int(time.time())
    data["issues"] = []
    issues = data["issues"]
    try:
        cid = container("weremote")
        data.update(json.loads(run("docker", "exec", cid, "/directory", "metrics", timeout=10)))
    except (ValueError, sp.SubprocessError, OpsError, OSError):
        issues.append("Contrôleur, supervision ou base indisponible")
    if data.get("owner_anomalies"):
        issues.append("Organisation sans propriétaire unique actif")
    if data.get("access") == "public":
        try:
            data["cert_days"] = certificates()
            if data["cert_days"] < 14:
                issues.append("Certificat public à renouveler sous 14 jours")
        except (ValueError, OSError, KeyError):
            issues.append("Vérification TLS publique impossible depuis cet hôte")
    if data["disk_pct"] >= 85:
        issues.append("Occupation disque supérieure ou égale à 85 %")
    if data["memory_pct"] >= 90:
        issues.append("Mémoire utilisée à 90 % ou plus")
    if data["load"] > data["cpu"] * 1.5:
        issues.append("Charge élevée du serveur")
    if data.get("sessions", 0) >= data.get("capacity", 1):
        issues.append("Limite de sessions du serveur atteinte")
    files = archives()
    if files:
        data["backup_h"] = round((time.time() - files[-1].stat().st_mtime) / 3600, 1)
    if not files or data["backup_h"] > 26 or previous("backup-error").get("failed"):
        issues.append("Sauvegarde absente ou vieille de plus de 26 h")
    elif ops.get("OPS_REMOTE"):
        last = previous("last-backup")
        if last.get("name") != files[-1].name or last.get("remote") != ops["OPS_REMOTE"]:
            issues.append("Copie hors site à vérifier")
    old = previous("health")
    if data.get("boot") and data.get("boot") == old.get("boot") and data["at"] > old["at"]:
        for name in ("rx", "tx"):
            key = name + "_bytes"
            if key in data and key in old:
                delta = max(0, data[key] - old[key])
                data[name + "_mbps"] = round(delta * 8 / (data["at"] - old["at"]) / 1e6, 3)
    for key, n, reason in [
        ("failed_login", 10, "Échecs de connexion répétés"),
        ("denied", 30, "Nombreux refus de la protection anti-abus"),
        ("smtp_errors", 1, "Erreur de messagerie SMTP"),
        ("firebase_errors", 3, "Échecs des notifications Firebase"),
    ]:
        if key in data:
            baseline = old.get(key, 0) if old.get("boot") == data.get("boot") else 0
            if data[key] - baseline >= n:
                issues.append(reason)
    return data


# The host must still be able to send mail if the controller is offline.
# Keep the original issue strings in the dashboard and in deduplication state.
ENGLISH_ISSUES = {
    "Contrôleur, supervision ou base indisponible": "Controller, monitoring service or database unavailable",
    "Organisation sans propriétaire unique actif": "An organization does not have exactly one active owner",
    "Certificat public à renouveler sous 14 jours": "Public certificate expires within 14 days",
    "Vérification TLS publique impossible depuis cet hôte": "Cannot verify public TLS from this host",
    "Occupation disque supérieure ou égale à 85 %": "Disk usage is at least 85%",
    "Mémoire utilisée à 90 % ou plus": "Memory usage is at least 90%",
    "Charge élevée du serveur": "High server load",
    "Limite de sessions du serveur atteinte": "Server session limit reached",
    "Sauvegarde absente ou vieille de plus de 26 h": "Backup missing or more than 26 hours old",
    "Copie hors site à vérifier": "Check the off-site backup",
    "Échecs de connexion répétés": "Repeated sign-in failures",
    "Nombreux refus de la protection anti-abus": "High number of requests blocked by abuse protection",
    "Erreur de messagerie SMTP": "SMTP delivery error",
    "Échecs des notifications Firebase": "Firebase notification failures",
}


def monitoring_message(subject, details, address):
    en = env.get("OPS_ALERT_LANGUAGE") == "en"
    host = urlsplit(env["DIRECTORY_ORIGIN"]).netloc
    art, tint = "shield", "#efeeff"
    issues = []
    if subject == "Alerte exploitation":
        title = "Monitoring alert" if en else "Alerte de supervision"
        intro = ("Check the following issues." if en else
                 "La supervision a détecté les anomalies suivantes.")
        issues = [ENGLISH_ISSUES.get(s, s) if en else s for s in details]
        art, tint = "alert", "#fff6e9"
    elif subject == "Retour à la normale":
        title = "Back to normal" if en else "Retour à la normale"
        intro = ("All monitoring checks are passing again. There are no active alerts."
                 if en else "Tous les contrôles de supervision sont de nouveau satisfaisants. Il n’y a plus d’alerte en cours.")
    elif subject == "Test de supervision":
        title = "Monitoring test successful" if en else "Test de supervision réussi"
        intro = ("This address receives WeRemote monitoring alerts. No action is needed."
                 if en else "Cette adresse reçoit les alertes de supervision WeRemote. Aucune action n’est nécessaire.")
    else:
        raise OpsError("Type de notification inconnu")

    root = Path(__file__).resolve().parents[1] / "cmd/directory/emails"
    cid = make_msgid()[1:-1]
    fields = {
        "Lang": "en" if en else "fr", "CID": cid, "Tint": tint, "Host": host,
        "Title": title, "Footer": "WeRemote monitoring" if en else "Supervision WeRemote",
    }
    # Reuse the controller's static outer table. Only insert escaped values,
    # never evaluate templates or interpolate into already-rendered data.
    body = '<p style="margin:0">' + html.escape(intro) + '</p>'
    if issues:
        body += '<ul style="padding:16px 18px 16px 36px;background:#fff6e8;color:#68441f;border-radius:12px">'
        body += "".join('<li style="padding:5px 0">' + html.escape(s) + '</li>' for s in issues)
        body += "</ul>"
    frame = (root / "frame.html").read_text(encoding="utf-8")
    markup = re.sub(
        r'{{(?:\.(\w+)|template "content" \.)}}',
        lambda m: html.escape(fields[m[1]]) if m[1] else body, frame,
    )
    msg = EmailMessage()
    msg["From"] = "WeRemote <" + env["DIRECTORY_SMTP_FROM"] + ">"
    msg["To"] = address
    msg["Date"] = formatdate(localtime=True)
    msg["Message-ID"] = "<" + cid + ">"
    msg["Subject"] = "WeRemote · " + title
    msg.set_content("\n\n".join([title, intro, *issues]), cte="quoted-printable")
    msg.add_alternative(markup, subtype="html", cte="quoted-printable")
    related = msg.get_payload()[-1]
    for key, name in (("logo", "logo"), ("art", art)):
        related.add_related((root / (name + ".png")).read_bytes(), maintype="image",
                            subtype="png", disposition="inline", cid=f"<{key}-{cid}>")
    related.set_param("type", "text/html")
    return msg


def notify(subject, details):
    address = ops.get("OPS_ALERT_EMAIL", "")
    if not re.fullmatch(r"[^@\s,<>]+@[^@\s,<>]+", address):
        raise OpsError("Définir OPS_ALERT_EMAIL")
    host, port = env["DIRECTORY_SMTP_ADDR"].rsplit(":", 1)
    ctx = ssl.create_default_context()
    implicit = env["DIRECTORY_SMTP_TLS"] == "implicit"
    msg = monitoring_message(subject, details, address)
    cls = smtplib.SMTP_SSL if implicit else smtplib.SMTP
    with cls(
        host.strip("[]"), int(port), timeout=15, **({"context": ctx} if implicit else {})
    ) as smtp:
        if not implicit:
            smtp.starttls(context=ctx)
        if env.get("DIRECTORY_SMTP_USER"):
            smtp.login(env["DIRECTORY_SMTP_USER"], env["DIRECTORY_SMTP_PASSWORD"])
        smtp.send_message(msg)


def watch():
    data = collect()
    old = previous("health")
    issues = data["issues"]
    changed = issues != old.get("issues", [])
    last = old.get("sent", 0)
    if changed or (issues and data["at"] - last >= 3600):
        notify(
            "Alerte exploitation" if issues else "Retour à la normale",
            issues or ["Les contrôles sont revenus à la normale."],
        )
        last = data["at"]
    data["sent"] = last
    atomic_state("health", data)
    print(" · ".join(issues) or "Contrôles réussis")


def dashboard(data):
    fields = [
        ("Organisations", "tenants"),
        ("Comptes enregistrés", "users"),
        ("Utilisateurs avec session valide", "logged_in"),
        ("Appareils en ligne", "online"),
        ("Appareils inscrits", "devices"),
        ("Interventions", "sessions"),
        ("Plafond serveur", "capacity"),
        ("Charge CPU sur 1 min", "load"),
        ("Mémoire utilisée (%)", "memory_pct"),
        ("Disque utilisé (%)", "disk_pct"),
        ("Âge de la sauvegarde (h)", "backup_h"),
        ("Réception TLS (Mbit/s)", "rx_mbps"),
        ("Envoi TLS (Mbit/s)", "tx_mbps"),
        ("Validité TLS (jours)", "cert_days"),
        ("Refus anti-abus", "denied"),
        ("Échecs de connexion", "failed_login"),
        ("Erreurs SMTP", "smtp_errors"),
        ("Erreurs Firebase", "firebase_errors"),
    ]
    cards = "".join(
        "<article>"
        + html.escape(label)
        + "<b>"
        + html.escape(str(data.get(key, "—")))
        + "</b></article>"
        for label, key in fields
    )
    state_text = " · ".join(data["issues"]) or "Contrôles réussis"
    print("""<!doctype html><html lang="fr"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline'">
<title>WeRemote · Exploitation</title>
<style>body{background:#f5f7fc;color:#192342;margin:5vh auto;padding:0 6%;max-width:970px;font:16px/1.5 system-ui}
strong{color:#5145da}main{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,230px),1fr));gap:14px}
article,p{background:white;border:1px solid #dfe4ee;padding:18px;border-radius:14px}b{display:block;font-size:30px}
p{border-left:5px solid #5145da}small{color:#596681}</style>
<strong>WeRemote</strong><h1>Exploitation</h1>""")
    print(
        "<small>État au",
        time.strftime("%d/%m/%Y à %H:%M %Z"),
        "·",
        html.escape(data.get("access", "indisponible")),
        "</small><p>" + html.escape(state_text) + "</p><main>" + cards + "</main>",
    )
    print(
        "<p>Les refus et les erreurs sont cumulés depuis le dernier démarrage du contrôleur. La charge CPU est exprimée pour",
        data["cpu"],
        "processeurs logiques.</p></html>",
    )


if __name__ == "__main__":
    os.umask(0o077)
    try:
        if sys.argv[1:] == ["signup-recipient"]:
            print(options().get("OPS_ALERT_EMAIL", ""))
            sys.exit(0)
        cfg = json.load(sys.stdin)
        project = cfg["name"]
        service = cfg["services"]["weremote"]
        env = service["environment"]
        state = Path(os.getenv("XDG_STATE_HOME") or Path.home() / ".local/state") / project
        state.mkdir(mode=0o700, parents=True, exist_ok=True)
        ops = options()
        command = sys.argv[1]
        with open(state / (command + ".lock"), "a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            if command == "audit":
                sys.exit(audit())
            elif command == "monitor":
                print(json.dumps(collect(), ensure_ascii=False, indent=2))
            elif command == "dashboard":
                dashboard(collect())
            elif command == "watch":
                watch()
            elif command == "alert-test":
                notify("Test de supervision", ["Le canal de supervision est opérationnel."])
                print("Test accepté par le serveur SMTP")
            elif command == "backup":
                try:
                    backup()
                except Exception:
                    atomic_state("backup-error", {"failed": True})
                    raise
                atomic_state("backup-error", {"failed": False})
            elif command == "restore-test" and len(sys.argv) == 4:
                restore_test(Path(sys.argv[2]), Path(sys.argv[3]))
            else:
                raise OpsError("Usage · ./directory.sh restore-test ARCHIVE CLÉ_AGE")
    except Exception as exc:
        # Never echo docker config, incident payloads, subprocess args or secrets.
        detail = str(exc) if isinstance(exc, OpsError) else type(exc).__name__
        if isinstance(exc, sp.CalledProcessError):
            detail = Path(exc.cmd[0]).name + " (code " + str(exc.returncode) + ")"
        if isinstance(exc, FileNotFoundError) and exc.filename in ("age", "docker", "rclone"):
            detail = "Installer " + exc.filename
        print("Échec de l’opération · " + detail, file=sys.stderr)
        sys.exit(2)
