"""No external delivery. Verify operator alert thresholds and state transitions."""

import importlib.util
import tempfile
from email import policy
from email.parser import BytesParser
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location(
    "ops", Path(__file__).resolve().parents[1] / "infrastructure/operations.py"
)
ops = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ops)

with tempfile.TemporaryDirectory(dir="/tmp") as tmp:
    ops.state = Path(tmp)
    ops.ops = {}
    data = dict(at=1000, boot=1, failed_login=10, issues=["incident"])
    with patch.object(ops, "collect", side_effect=lambda: dict(data)), patch.object(
        ops, "notify"
    ) as notify:
        ops.watch()
        ops.watch()
        assert notify.call_count == 1
        data["issues"] = []
        ops.watch()
        assert notify.call_count == 2 and notify.call_args.args[0] == "Retour à la normale"
        notify.side_effect = OSError()
        data["issues"] = ["retry"]
        try:
            ops.watch()
            raise AssertionError("missing mail error")
        except OSError:
            assert ops.previous("health")["issues"] == []
    sample = b'{"boot":1,"failed_login":20,"denied":30,"smtp_errors":1,"firebase_errors":3}'
    with patch.object(
        ops, "system_info", return_value=dict(disk_pct=0, memory_pct=0, load=0, cpu=1)
    ), patch.object(ops, "container", return_value="fixture"), patch.object(
        ops, "run", return_value=sample
    ):
        result = ops.collect()
        assert len(result["issues"]) == 5, result
        ops.atomic_state("health", result)
        assert len(ops.collect()["issues"]) == 1
    with patch.object(ops, "container", side_effect=ops.OpsError("offline")):
        assert "Contrôleur, supervision ou base indisponible" in ops.collect()["issues"]
    print("PASS: thresholds, duplicate suppression, recovery and retry on SMTP failure")

# The host can render all monitoring templates without the Go process.

for lang in ("fr", "en"):
    ops.env = dict(OPS_ALERT_LANGUAGE=lang, DIRECTORY_ORIGIN="https://console.example.org",
                   DIRECTORY_SMTP_FROM="mailer@example.org")
    for subject in ("Alerte exploitation", "Retour à la normale", "Test de supervision"):
        sample = list(ops.ENGLISH_ISSUES) + ['<tag> & "test"']
        msg = ops.monitoring_message(subject, sample, "ops@example.org")
        msg = BytesParser(policy=policy.default).parsebytes(msg.as_bytes())
        assert msg.get_content_type() == "multipart/alternative"
        plain, related = msg.iter_parts()
        markup, logo, art = related.iter_parts()
        text = plain.get_content()
        content = markup.get_content()
        assert 'lang="' + lang + '"' in content and "{{" not in content
        assert 'console.example.org' in content and 'href=' not in content
        assert msg["Subject"].split(" · ")[1] in text
        for image in (logo, art):
            assert image.get_content_type() == "image/png"
            assert "cid:" + image["Content-ID"][1:-1] in content
        if subject == "Alerte exploitation":
            assert "<tag>" in text and "&lt;tag&gt;" in content
            for fr, en in ops.ENGLISH_ISSUES.items():
                assert (en if lang == "en" else fr) in text
        else:
            assert "<tag>" not in text
print("PASS: monitoring messages in both languages with inline illustrations and plain text")
