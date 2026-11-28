#!/usr/bin/env python3
"""P6.2 WebDAV 异地备份验收：真实 AMD64 Compose 容器 + 真实 HTTP WebDAV。

测试 WebDAV 是仓库内的 Python 标准库端点（scripts/p62-webdav.py），
只用于验收真实 HTTP 协议，不引入云服务商或产品运行时依赖。
"""
from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

BASE = os.environ.get("P62_BASE", "http://127.0.0.1:18093")
PASSWORD = os.environ["LOCALHUB_ADMIN_PASSWORD"]
WEBDAV_PASSWORD = os.environ.get("P62_WEBDAV_PASSWORD", "P62-WebDAV-Passw0rd!")
WEBDAV_URL = os.environ.get("P62_WEBDAV_URL", "http://p62-webdav:18095")
WEBDAV_CONTAINER = os.environ.get("P62_WEBDAV_CONTAINER", "p62-webdav")
DATA_DIR = Path(os.environ["P62_DATA_DIR"]).resolve()
WEBDAV_ROOT = Path(os.environ.get("P62_WEBDAV_ROOT", str(DATA_DIR.parent / ".p62-webdav"))).resolve()
OUT = Path(os.environ.get("P62_ARTIFACT_DIR", "ci-artifacts/p62"))
OUT.mkdir(parents=True, exist_ok=True)
STATE = OUT / "p62-state.json"
BACKUP_DIR = DATA_DIR / "backups"
jar = CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def call(method: str, path: str, body=None, raw: bytes | None = None, content_type: str | None = None):
    data = raw if raw is not None else (None if body is None else json.dumps(body).encode())
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if body is not None and raw is None:
        req.add_header("Content-Type", "application/json")
    if content_type:
        req.add_header("Content-Type", content_type)
    try:
        with opener.open(req, timeout=30) as resp:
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


def guest(method: str, path: str):
    req = urllib.request.Request(BASE + path, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, resp.read()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read()


def login() -> None:
    status, body = call("POST", "/api/auth/login", {"username": "admin", "password": PASSWORD})
    assert status == 200 and body.get("role") == "admin", (status, body)
    print("login PASS")


def dump(name: str, obj) -> None:
    (OUT / name).write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n")
    print(name, "written")


def webdav_payload(**changes):
    payload = {
        "enabled": True,
        "url": WEBDAV_URL,
        "username": "nas",
        "password": WEBDAV_PASSWORD,
        "remote_dir": "/remote",
    }
    payload.update(changes)
    return payload


def runs() -> list[dict]:
    status, body = call("GET", "/api/admin/backup/runs")
    assert status == 200, (status, body)
    return body["items"]


def get_run(run_id: str) -> dict:
    for item in runs():
        if item["id"] == run_id:
            return item
    raise AssertionError("找不到备份版本：" + run_id)


def wait_run(run_id: str, timeout: float = 90) -> dict:
    deadline = time.time() + timeout
    while time.time() < deadline:
        item = get_run(run_id)
        if item["status"] in ("success", "failed"):
            return item
        time.sleep(0.25)
    raise AssertionError("本地备份未在时限内结束：" + run_id)


def wait_remote(run_id: str, timeout: float = 90) -> dict:
    deadline = time.time() + timeout
    while time.time() < deadline:
        item = get_run(run_id)
        if item.get("remote_status") in ("success", "failed"):
            return item
        time.sleep(0.25)
    raise AssertionError("远程上传未在时限内结束：" + run_id)


def start_backup() -> dict:
    status, body = call("POST", "/api/admin/backup/run", {})
    assert status == 202, (status, body)
    return body


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def remote_files() -> list[Path]:
    remote = WEBDAV_ROOT / "remote"
    remote.mkdir(parents=True, exist_ok=True)
    return sorted(p for p in remote.glob("localhub-backup-*.tar.gz") if p.is_file())


def docker(*args: str, check: bool = True) -> subprocess.CompletedProcess:
    result = subprocess.run(["docker", *args], text=True, capture_output=True)
    if check and result.returncode != 0:
        raise AssertionError(result.stderr.strip() or result.stdout.strip())
    return result


def wait_webdav_test() -> None:
    deadline = time.time() + 30
    while time.time() < deadline:
        status, body = call("POST", "/api/admin/backup/webdav/test", webdav_payload())
        if status == 200 and body.get("ok") is True:
            return
        time.sleep(0.5)
    raise AssertionError("WebDAV 测试容器未恢复可连接状态")


def parallel_retry(run_id: str) -> list[tuple[int, object]]:
    cookie = "; ".join(f"{c.name}={c.value}" for c in jar)
    results: list[tuple[int, object]] = []

    def one() -> None:
        req = urllib.request.Request(
            BASE + f"/api/admin/backup/runs/{run_id}/remote-retry",
            data=b"{}",
            method="POST",
        )
        req.add_header("Content-Type", "application/json")
        req.add_header("Cookie", cookie)
        try:
            with urllib.request.urlopen(req, timeout=20) as resp:
                results.append((resp.status, json.loads(resp.read() or b"{}")))
        except urllib.error.HTTPError as exc:
            payload = exc.read()
            try:
                parsed = json.loads(payload) if payload else None
            except json.JSONDecodeError:
                parsed = payload.decode(errors="replace")
            results.append((exc.code, parsed))

    threads = [threading.Thread(target=one) for _ in range(2)]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    return results


def verify() -> None:
    # P1/P2/P3/P4/P5 基本回归与访客边界。
    assert guest("GET", "/api/admin/backup/webdav")[0] == 401
    assert guest("POST", "/api/admin/backup/runs/not-a-run/remote-retry")[0] == 401
    assert guest("GET", "/api/auth/status")[0] == 200
    assert guest("GET", "/api/bookmarks")[0] == 200
    login()

    created = call("POST", "/api/admin/bookmarks", {
        "name": "P6.2 WebDAV 业务书签",
        "lan_url": "http://webdav-backup.lan:8080",
        "wan_url": "https://webdav-backup.example.com",
        "description": "P6.2 远程备份验收业务数据",
        "visibility": "public",
    })
    assert created[0] == 201, created
    assert call("GET", "/api/bookmarks/layout")[0] == 200
    assert call("GET", "/api/admin/network/targets")[0] == 200
    docker_status = call("GET", "/api/admin/docker/status")
    assert docker_status[0] == 200 and docker_status[1].get("read_only") is True, docker_status

    # 默认关闭且不泄露密码。
    status, cfg = call("GET", "/api/admin/backup/webdav")
    assert status == 200, (status, cfg)
    assert cfg["enabled"] is False and cfg["password_set"] is False, cfg
    assert cfg["state"] == "disabled", cfg
    assert "password" not in cfg, cfg
    dump("p62-default.json", cfg)
    print("default disabled PASS")

    # 非法地址阻断：云元数据地址不能保存。
    bad = call("PUT", "/api/admin/backup/webdav", webdav_payload(url="http://169.254.169.254/latest"))
    assert bad[0] == 400 and bad[1].get("error") == "invalid_webdav_settings", bad
    assert "password" not in json.dumps(bad[1], ensure_ascii=False).lower()
    print("unsafe address PASS")

    # 保存、连接成功、密码脱敏。
    saved = call("PUT", "/api/admin/backup/webdav", webdav_payload())
    assert saved[0] == 200, saved
    assert saved[1]["enabled"] is True and saved[1]["password_set"] is True, saved[1]
    assert saved[1]["url"] == WEBDAV_URL + "/", saved[1]
    assert "password" not in saved[1], saved[1]
    assert WEBDAV_PASSWORD not in json.dumps(saved[1], ensure_ascii=False)
    dump("p62-saved.json", saved[1])
    print("save and masking PASS")

    tested = call("POST", "/api/admin/backup/webdav/test", webdav_payload())
    assert tested[0] == 200 and tested[1]["ok"] is True, tested
    assert tested[1]["state"] == "connected", tested[1]
    wrong = call("POST", "/api/admin/backup/webdav/test", webdav_payload(password="definitely-wrong-password"))
    assert wrong[0] == 200 and wrong[1]["ok"] is False, wrong
    assert wrong[1]["state"] == "failed", wrong[1]
    assert "definitely-wrong-password" not in json.dumps(wrong[1], ensure_ascii=False)
    restored = call("POST", "/api/admin/backup/webdav/test", webdav_payload())
    assert restored[0] == 200 and restored[1]["ok"] is True, restored
    dump("p62-connect-tests.json", {"success": tested[1], "wrong": wrong[1]})
    print("connection success/failure PASS")

    # 本地成功 -> 自动上传 -> 远程文件大小与哈希验证。
    manual = start_backup()
    local = wait_run(manual["id"])
    assert local["status"] == "success", local
    remote = wait_remote(manual["id"])
    assert remote["remote_status"] == "success", remote
    local_path = BACKUP_DIR / local["file_name"]
    remote_path = WEBDAV_ROOT / "remote" / local["file_name"]
    dump("p62-file-check.json", {
        "data_dir": str(DATA_DIR),
        "backup_dir": str(BACKUP_DIR),
        "local": local,
        "local_path": str(local_path),
        "local_exists": local_path.exists(),
        "backup_dir_exists": BACKUP_DIR.exists(),
        "backup_dir_listing": sorted(x.name for x in BACKUP_DIR.iterdir()) if BACKUP_DIR.is_dir() else [],
        "remote_exists": remote_path.exists(),
    })
    assert local_path.is_file() and remote_path.is_file(), (local_path, remote_path)
    assert remote["remote_size_bytes"] == local["size_bytes"] == remote_path.stat().st_size, remote
    assert remote["remote_sha256"] == local["sha256"] == sha256_file(remote_path), remote
    assert remote["remote_path"] == f"{WEBDAV_URL}/remote/{local['file_name']}", remote
    assert remote["remote_attempts"] == 1, remote
    assert len(remote_files()) == 1, remote_files()
    dump("p62-upload-success.json", {
        "id": local["id"], "size": local["size_bytes"], "sha256": local["sha256"],
        "remote_path": remote["remote_path"], "remote_attempts": remote["remote_attempts"],
        "local_unchanged": False,
    })
    print("auto upload PASS")

    # 本地失败阻断上传。
    count_before = len(remote_files())
    os.chmod(BACKUP_DIR, 0o500)
    failed_local = start_backup()
    failed_local = wait_run(failed_local["id"])
    assert failed_local["status"] == "failed", failed_local
    assert failed_local.get("remote_status", "") == "", failed_local
    assert len(remote_files()) == count_before, "本地失败仍产生了远程上传"
    os.chmod(BACKUP_DIR, 0o750)
    dump("p62-local-failure.json", {
        "id": failed_local["id"], "status": failed_local["status"],
        "error": failed_local.get("error", ""), "remote_status": failed_local.get("remote_status", ""),
        "remote_files": len(remote_files()),
    })
    print("local failure blocks upload PASS")

    # WebDAV 停止：本地仍成功，远程单独失败，主服务不受影响。
    docker("stop", WEBDAV_CONTAINER)
    isolated = start_backup()
    isolated = wait_run(isolated["id"])
    assert isolated["status"] == "success", isolated
    isolated = wait_remote(isolated["id"])
    assert isolated["remote_status"] == "failed", isolated
    # Docker 内停掉 sidecar 可能表现为连接拒绝，也可能表现为内嵌 DNS 暂时失败；两者都属远程失败。
    assert isolated.get("remote_error"), isolated
    local_path = BACKUP_DIR / isolated["file_name"]
    assert local_path.is_file() and sha256_file(local_path) == isolated["sha256"], isolated
    assert WEBDAV_PASSWORD not in json.dumps(isolated, ensure_ascii=False)
    assert call("GET", "/health")[0] == 200
    assert call("GET", "/api/bookmarks")[0] == 200
    assert call("GET", "/api/admin/docker/status")[0] == 200
    dump("p62-remote-failure-isolation.json", {
        "id": isolated["id"], "status": isolated["status"],
        "remote_status": isolated["remote_status"], "remote_error": isolated["remote_error"],
        "local_sha256": isolated["sha256"], "local_file_exists": True,
        "health": 200, "bookmarks": 200, "docker": 200,
    })
    print("remote failure isolation PASS")

    # 恢复 WebDAV，单版本重试；并发请求只能有一个进入上传。
    docker("start", WEBDAV_CONTAINER)
    wait_webdav_test()
    before_runs = len(runs())
    before_files = len(remote_files())
    results = parallel_retry(isolated["id"])
    statuses = sorted(status for status, _ in results)
    assert statuses == [202, 409], results
    retried = wait_remote(isolated["id"])
    assert retried["remote_status"] == "success", retried
    assert retried["remote_attempts"] == 2, retried
    assert len(runs()) == before_runs, "重试新增了本地备份版本"
    assert len(remote_files()) == before_files + 1, (before_files, len(remote_files()))
    again = call("POST", f"/api/admin/backup/runs/{isolated['id']}/remote-retry", {})
    assert again[0] == 409 and again[1].get("error") == "remote_already_success", again
    dump("p62-retry.json", {
        "id": isolated["id"], "parallel_results": results, "remote_status": retried["remote_status"],
        "remote_attempts": retried["remote_attempts"], "local_runs_unchanged": True,
        "remote_files_before": before_files, "remote_files_after": len(remote_files()),
        "repeat_after_success": again,
    })
    print("retry and concurrency PASS")

    # 重启前状态。
    status, hist = call("GET", "/api/admin/backup/runs")
    assert status == 200, (status, hist)
    cfg = call("GET", "/api/admin/backup/webdav")[1]
    assert cfg["enabled"] is True and cfg["password_set"] is True and cfg["state"] == "connected", cfg
    assert cfg.get("last_test_at"), cfg
    STATE.write_text(json.dumps({
        "config": cfg,
        "run_count": len(hist["items"]),
        "success_id": manual["id"],
        "failed_id": isolated["id"],
        "remote_files": len(remote_files()),
        "remote_statuses": {x["id"]: x.get("remote_status", "") for x in hist["items"]},
    }, ensure_ascii=False, indent=2) + "\n")
    print("pre-restart state written")


def after_restart() -> None:
    assert login() is None
    before = json.loads(STATE.read_text())
    status, cfg = call("GET", "/api/admin/backup/webdav")
    assert status == 200, (status, cfg)
    assert cfg["enabled"] == before["config"]["enabled"], cfg
    assert cfg["password_set"] is True and "password" not in cfg, cfg
    assert cfg["url"] == before["config"]["url"] and cfg["remote_dir"] == "/remote", cfg
    assert cfg.get("last_test_at") == before["config"].get("last_test_at"), (cfg, before["config"])
    hist = runs()
    assert len(hist) == before["run_count"], (len(hist), before["run_count"])
    for run_id, remote_status in before["remote_statuses"].items():
        current = get_run(run_id)
        assert current.get("remote_status", "") == remote_status, (run_id, current)
    assert len(remote_files()) == before["remote_files"], (len(remote_files()), before["remote_files"])
    assert call("GET", "/health")[0] == 200
    assert call("GET", "/api/bookmarks")[0] == 200
    assert call("GET", "/api/admin/docker/status")[0] == 200
    dump("p62-restart.json", {
        "webdav_config_persisted": True,
        "password_set": cfg["password_set"],
        "last_test_at": cfg.get("last_test_at"),
        "run_count": len(hist),
        "remote_files": len(remote_files()),
        "remote_statuses": before["remote_statuses"],
        "health": 200,
        "bookmarks": 200,
        "docker": 200,
    })
    print("restart persistence PASS")


if __name__ == "__main__":
    command = sys.argv[1] if len(sys.argv) > 1 else "verify"
    if command == "verify":
        WEBDAV_ROOT.mkdir(parents=True, exist_ok=True)
        verify()
    elif command == "after-restart":
        after_restart()
    else:
        raise SystemExit("unknown command: " + command)
