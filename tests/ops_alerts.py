"""No external delivery. Verify operator alert thresholds and state transitions."""

import importlib.util
import tempfile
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
