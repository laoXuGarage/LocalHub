#!/usr/bin/env python3
"""P6.1 本地备份验收：真实 AMD64 Compose 容器、真实 SQLite 快照与真实归档校验。

不伪造备份文件，不伪造成功状态。所有 tar.gz、SHA-256、SQLite 查询均来自
LocalHub 通过 HTTP API 创建的真实备份；目录/保留/失败隔离来自真实文件系统。
"""
import hashlib
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

BASE = os.environ.get("P61_BASE", "http://127.0.0.1:18092")
PASSWORD = os.environ["LOCALHUB_ADMIN_PASSWORD"]
DATA_DIR = Path(os.environ["P61_DATA_DIR"]).resolve()
OUT = Path(os.environ.get("P61_ARTIFACT_DIR", "ci-artifacts/p61"))
OUT.mkdir(parents=True, exist_ok=True)
STATE = OUT / "p61-state.json"
BACKUP_DIR = DATA_DIR / "backups"
jar = CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def call(method, path, body=None, raw=None, content_type=None):
    data = raw if raw is not None else (None if body is None else json.dumps(body).encode())
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if body is not None and raw is None:
        req.add_header("Content-Type", "application/json")
    if content_type:
        req.add_header("Content-Type", content_type)
    try:
        with opener.open(req, timeout=20) as resp:
            payload = resp.read()
            try:
                return resp.status, json.loads(payload) if payload else None
            except json.JSONDecodeError:
                return resp.status, payload.decode(errors="replace")
    except urllib.error.HTTPError as exc:
        payload = exc.read()
        try:
            parsed = json.loads(payload) if payload else None
        except json.JSONDecodeError:
            parsed = payload.decode(errors="replace")
        return exc.code, parsed


def guest(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, resp.read()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read()


def login():
    status, body = call("POST", "/api/auth/login", {"username": "admin", "password": PASSWORD})
    assert status == 200 and body.get("role") == "admin", (status, body)
    print("login PASS")


def dump(name, obj):
    (OUT / name).write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n")
    print(name, "written")


def wait_run(run_id, timeout=60):
    deadline = time.time() + timeout
    while time.time() < deadline:
        status, body = call("GET", "/api/admin/backup/runs")
        assert status == 200, (status, body)
        for item in body["items"]:
            if item["id"] == run_id:
                if item["status"] in ("success", "failed"):
                    return item
                break
        time.sleep(0.2)
    raise AssertionError("备份未在时限内结束：" + run_id)


def start_backup(expect=202):
    status, body = call("POST", "/api/admin/backup/run", {})
    assert status == expect, (status, body)
    return body


def archive_verify(run, expect_icons=None):
    path = BACKUP_DIR / run["file_name"]
    assert path.exists(), path
    assert path.stat().st_size == run["size_bytes"], (path.stat().st_size, run["size_bytes"])
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    assert h.hexdigest() == run["sha256"], "归档 SHA-256 与版本记录不一致"
    with tarfile.open(path, "r:gz") as tf:
        names = tf.getnames()
        assert names[0] == "manifest.json", names[:3]
        manifest = json.load(tf.extractfile("manifest.json"))
        assert manifest["format"] == "localhub-backup-v1", manifest
        assert manifest["version_id"] == run["id"], (manifest["version_id"], run["id"])
        assert manifest["schema_version"] == run["schema_version"]
        assert manifest["excluded_tables"] == ["sessions", "login_attempts"], manifest
        entries = {"manifest.json": None, manifest["database"]["path"]: manifest["database"]}
        for icon in manifest["icons"]:
            entries[icon["path"]] = icon
        for name in names[1:]:
            assert name in entries, "清单外条目：" + name
            meta = entries[name]
            assert meta is not None, name
            data = tf.extractfile(name).read()
            assert len(data) == meta["size"], (name, len(data), meta["size"])
            assert hashlib.sha256(data).hexdigest() == meta["sha256"], "条目哈希不一致：" + name
        if expect_icons is not None:
            assert len(manifest["icons"]) >= expect_icons, manifest["icons"]
        db_bytes = tf.extractfile(manifest["database"]["path"]).read()
        assert hashlib.sha256(db_bytes).hexdigest() == manifest["database"]["sha256"]
    tmp = Path(tempfile.mkdtemp(prefix="p61-db-")) / "snapshot.db"
    tmp.write_bytes(db_bytes)
    con = sqlite3.connect(tmp)
    try:
        assert con.execute("PRAGMA integrity_check").fetchone()[0] == "ok"
        assert con.execute("SELECT COUNT(*) FROM sessions").fetchone()[0] == 0
        assert con.execute("SELECT COUNT(*) FROM login_attempts").fetchone()[0] == 0
        assert con.execute("SELECT COUNT(*) FROM admin_users").fetchone()[0] == 1
        assert con.execute("SELECT COUNT(*) FROM bookmarks").fetchone()[0] >= 1
        hash_value = con.execute("SELECT password_hash FROM admin_users LIMIT 1").fetchone()[0]
        assert hash_value.startswith("$2"), hash_value[:8]
    finally:
        con.close()
        shutil.rmtree(tmp.parent, ignore_errors=True)
    return {
        "id": run["id"],
        "file": run["file_name"],
        "size_bytes": run["size_bytes"],
        "sha256": run["sha256"],
        "icons": len(manifest["icons"]),
        "schema_version": manifest["schema_version"],
        "sessions_excluded": True,
        "login_attempts_excluded": True,
        "db_integrity": "ok",
        "tar_integrity": "ok",
    }


def settings_payload(overview, **changes):
    st = overview["settings"]
    out = {
        "backup_dir": st["backup_dir"],
        "retention": st["retention"],
        "schedule_mode": st["schedule_mode"],
        "schedule_time": st["schedule_time"],
        "schedule_weekday": st["schedule_weekday"],
        "interval_minutes": st["interval_minutes"],
    }
    out.update(changes)
    return out


def verify():
    # 访客边界、P1/P2/P3/P4 基本回归。
    assert guest("GET", "/api/admin/backup/overview")[0] == 401
    assert guest("POST", "/api/admin/backup/run", {})[0] == 401
    assert guest("GET", "/api/auth/status")[0] == 200
    assert guest("GET", "/api/bookmarks")[0] == 200
    assert guest("GET", "/api/network/targets")[0] == 200
    login()

    created = call("POST", "/api/admin/bookmarks", {
        "name": "P6.1 备份业务书签",
        "lan_url": "http://backup.lan:8080",
        "wan_url": "https://backup.example.com",
        "description": "P6.1 完整业务数据",
        "visibility": "public",
    })
    assert created[0] == 201, created
    bid = created[1]["id"]
    png = bytes.fromhex("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d4944415478da63fcffff1f0005fe02fea7d9f7b20000000049454e44ae426082")
    up = call("PUT", f"/api/admin/bookmarks/{bid}/icon", raw=png, content_type="image/png")
    assert up[0] == 200 and up[1].get("has_icon") is True, up
    assert call("GET", "/api/bookmarks/layout")[0] == 200
    assert call("GET", "/api/admin/network/targets")[0] == 200
    docker = call("GET", "/api/admin/docker/status")
    assert docker[0] == 200 and docker[1]["read_only"] is True, docker

    status, overview = call("GET", "/api/admin/backup/overview")
    assert status == 200, (status, overview)
    st = overview["settings"]
    assert st["schedule_mode"] == "daily" and st["schedule_time"] == "03:00", st
    assert st["retention"] == 7, st
    assert overview["directory"]["writable"] is True, overview["directory"]
    assert overview["next_run_at"].endswith("+08:00") and "03:00" in overview["next_run_at"], overview
    dump("p61-defaults.json", {"settings": st, "directory": overview["directory"], "next_run_at": overview["next_run_at"]})

    # 手动备份：真实归档、hash、清单、数据库快照与敏感表清理。
    manual = start_backup()
    done = wait_run(manual["id"], timeout=120)
    assert done["status"] == "success", done
    report = archive_verify(done, expect_icons=1)
    files = sorted(BACKUP_DIR.glob("localhub-backup-*.tar.gz"))
    assert len(files) == 1, files
    dump("p61-manual.json", report)
    print("manual backup PASS", report["file"])

    # 默认保留 7 个成功版本；失败不占名额在下一阶段单独验证。
    st_payload = settings_payload(overview, retention=7, schedule_mode="manual")
    assert call("PUT", "/api/admin/backup/settings", st_payload)[0] == 200
    created_runs = []
    for i in range(8):
        run = start_backup()
        finished = wait_run(run["id"], timeout=60)
        assert finished["status"] == "success", finished
        created_runs.append(finished["id"])
    status, overview = call("GET", "/api/admin/backup/overview")
    assert status == 200 and overview["success_count"] == 7, overview
    status, hist = call("GET", "/api/admin/backup/runs")
    successes = [x for x in hist["items"] if x["status"] == "success"]
    assert len(successes) == 7, len(successes)
    files = sorted(BACKUP_DIR.glob("localhub-backup-*.tar.gz"))
    assert len(files) == 7, len(files)
    old_file = "localhub-backup-" + created_runs[0] + ".tar.gz"
    assert not (BACKUP_DIR / old_file).exists(), "最早成功版本未被清理"
    dump("p61-retention.json", {
        "retention": 7,
        "created": len(created_runs) + 1,
        "success_records": len(successes),
        "archive_files": len(files),
        "oldest_removed": old_file,
        "latest_preserved": (BACKUP_DIR / successes[0]["file_name"]).exists(),
    })
    print("retention 7 PASS")

    # 目录不可写：失败记录可查询，已有成功版本与主服务不受影响。
    os.chmod(BACKUP_DIR, 0o500)
    failed = start_backup()
    failed_done = wait_run(failed["id"], timeout=60)
    assert failed_done["status"] == "failed" and failed_done["error"], failed_done
    assert call("GET", "/health")[0] == 200
    assert call("GET", "/api/bookmarks")[0] == 200
    status, overview = call("GET", "/api/admin/backup/overview")
    assert status == 200 and overview["success_count"] == 7, overview
    dump("p61-failure.json", {
        "failed_id": failed_done["id"],
        "error": failed_done["error"],
        "success_count": overview["success_count"],
        "health": 200,
        "bookmarks": 200,
    })
    os.chmod(BACKUP_DIR, 0o750)
    print("failure isolation PASS")

    # 并发：大图标使首个备份保持执行中，第二个请求必须 409。
    big = DATA_DIR / "icons" / "p61-concurrency.bin"
    with big.open("wb") as f:
        f.write(os.urandom(32 * 1024 * 1024))
    first = start_backup()
    second_status, second = call("POST", "/api/admin/backup/run", {})
    assert second_status == 409, (second_status, second)
    first_done = wait_run(first["id"], timeout=120)
    assert first_done["status"] == "success", first_done
    big.unlink(missing_ok=True)
    # 用 7 个正常版本把带测试大文件的版本挤出保留窗口，最终只保留正常业务归档。
    for _ in range(7):
        run = start_backup()
        assert wait_run(run["id"], timeout=60)["status"] == "success"
    assert not (BACKUP_DIR / first_done["file_name"]).exists(), "并发测试大归档未被保留策略清理"
    dump("p61-concurrency.json", {"first": first["id"], "second_status": second_status, "second": second})
    print("concurrency PASS")

    # 自动间隔计划：真实 Scheduler 自动触发一次 interval 备份。
    assert call("PUT", "/api/admin/backup/settings", settings_payload(overview, schedule_mode="interval", interval_minutes=1))[0] == 200
    auto = None
    deadline = time.time() + 100
    while time.time() < deadline:
        status, hist = call("GET", "/api/admin/backup/runs")
        assert status == 200, (status, hist)
        for item in hist["items"]:
            if item["trigger"] == "interval" and item["status"] == "success":
                auto = item
                break
        if auto:
            break
        time.sleep(1)
    assert auto, "自动间隔计划未触发"
    dump("p61-auto.json", {"trigger": auto["trigger"], "status": auto["status"], "id": auto["id"]})
    print("auto interval PASS")
    settings, overview = call("GET", "/api/admin/backup/overview")
    STATE.write_text(json.dumps({
        "settings": overview["settings"],
        "success_count": overview["success_count"],
        "total": len((call("GET", "/api/admin/backup/runs")[1])["items"]),
        "last_auto_at": overview["settings"].get("last_auto_at", ""),
    }, ensure_ascii=False, indent=2) + "\n")


def after_restart():
    assert login() is None
    status, overview = call("GET", "/api/admin/backup/overview")
    assert status == 200, (status, overview)
    before = json.loads(STATE.read_text())
    st = overview["settings"]
    assert st["schedule_mode"] == before["settings"]["schedule_mode"], st
    assert st["interval_minutes"] == before["settings"]["interval_minutes"], st
    assert st["retention"] == 7, st
    assert st.get("last_auto_at") == before["last_auto_at"], (st.get("last_auto_at"), before["last_auto_at"])
    status, hist = call("GET", "/api/admin/backup/runs")
    assert status == 200 and len(hist["items"]) >= 1, hist
    assert any(x["status"] == "success" for x in hist["items"]), hist
    dump("p61-restart.json", {
        "settings_persisted": True,
        "last_auto_at_persisted": st.get("last_auto_at"),
        "history_total": len(hist["items"]),
        "success_records": overview["success_count"],
    })
    print("restart persistence PASS")


if __name__ == "__main__":
    cmd = sys.argv[1] if len(sys.argv) > 1 else "verify"
    if cmd == "verify":
        verify()
    elif cmd == "after-restart":
        after_restart()
    else:
        raise SystemExit("unknown command: " + cmd)
