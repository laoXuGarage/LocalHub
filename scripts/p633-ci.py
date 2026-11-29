#!/usr/bin/env python3
"""P6.3.3 恢复管理界面验收：通过真实 HTTP API 驱动已验收的 P6.3.1/P6.3.2 接口。

覆盖：
- 备份版本列表、零图标内容范围预览（available=false）；
- 上传真实 PNG 图标后创建备份，all 预览显示图标数量；
- all、icons、config 三类真实恢复均 succeeded，恢复前快照 ready；
- 恢复任务列表持久化，刷新/重新查询仍可读取；
- 访客直接调用恢复列表/预览接口返回 401；
- 原始备份归档 SHA-256 在恢复前后保持不变。

运行环境变量：
  P633_BASE            服务地址，默认 http://127.0.0.1:18094
  P633_DATA_DIR        Compose 挂载的数据目录（宿主机绝对路径）
  LOCALHUB_ADMIN_PASSWORD  首次初始化管理员密码
  P633_ARTIFACT_DIR    证据输出目录
"""
import base64
import hashlib
import json
import os
import sys
import time
import urllib.error
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

BASE = os.environ.get("P633_BASE", "http://127.0.0.1:18094")
PASSWORD = os.environ["LOCALHUB_ADMIN_PASSWORD"]
DATA_DIR = Path(os.environ["P633_DATA_DIR"]).resolve()
OUT = Path(os.environ.get("P633_ARTIFACT_DIR", "ci-artifacts/p633")).resolve()
OUT.mkdir(parents=True, exist_ok=True)
DB_PATH = DATA_DIR / "localhub.db"

jar = CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
anonymous = urllib.request.build_opener()

# 8x8 不透明 PNG，足以触发真实图标归档与 icons scope。
PNG_8X8 = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAFUlEQVR42mP8z8BQz0B"
    "mYGBgBGJhYGBgYGBgAAAwAAH+0n0zAAAAAElFTkSuQmCC"
)


def request(opener_obj, method, path, body=None, content_type="application/json"):
    data = None
    if body is not None:
        data = body if isinstance(body, bytes) else json.dumps(body).encode()
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", content_type)
    try:
        with opener_obj.open(req, timeout=30) as resp:
            code, payload = resp.status, resp.read()
    except urllib.error.HTTPError as exc:
        code, payload = exc.code, exc.read()
    try:
        parsed = json.loads(payload) if payload else None
    except json.JSONDecodeError:
        parsed = payload.decode(errors="replace")
    return code, parsed


def call(method, path, body=None, expect=None):
    code, parsed = request(opener, method, path, body)
    if expect is not None and code != expect:
        raise AssertionError(f"{method} {path} HTTP {code}: {parsed}")
    return code, parsed


def dump(name, obj):
    (OUT / name).write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n")
    print(name, "written")


def login():
    _, body = call("POST", "/api/auth/login", {"username": "admin", "password": PASSWORD}, 200)
    assert body.get("role") == "admin", body
    print("login PASS")


def bookmarks():
    _, body = call("GET", "/api/bookmarks", expect=200)
    return body["items"]


def ensure_bookmark():
    items = bookmarks()
    if items:
        return items[0]["id"]
    _, body = call("POST", "/api/admin/bookmarks", {
        "name": "P633 Smoke Bookmark",
        "lan_url": "http://p633.local",
        "visibility": "public",
        "enabled": True,
    }, 201)
    return body["id"]


def archive_sha(run):
    path = DATA_DIR / "backups" / run["file_name"]
    assert path.exists(), path
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    assert digest == run["sha256"], (digest, run["sha256"])
    return digest


def wait_backup(run_id, timeout=90):
    deadline = time.time() + timeout
    while time.time() < deadline:
        _, body = call("GET", "/api/admin/backup/runs", expect=200)
        for item in body["items"]:
            if item["id"] == run_id and item["status"] in ("success", "failed"):
                return item
        time.sleep(0.3)
    raise AssertionError("backup did not finish: " + run_id)


def start_backup():
    for _ in range(20):
        code, body = call("POST", "/api/admin/backup/run", {})
        if code == 202:
            return body
        if code != 409:
            raise AssertionError(f"POST /api/admin/backup/run HTTP {code}: {body}")
        time.sleep(0.5)
    raise AssertionError("backup remains rejected after 10s")


def preview(run_id, scope):
    _, body = call("POST", f"/api/admin/backup/runs/{run_id}/restore-preview", {"scope": scope}, 200)
    assert body["state"] == "ready", body
    return body


def start_restore(run_id, p):
    code, body = call("POST", f"/api/admin/backup/runs/{run_id}/restore", {
        "scope": p["scope"],
        "confirm": True,
        "expected_sha256": p["sha256"],
    }, 202)
    assert body["state"] in ("validating", "snapshotting", "ready", "restoring"), body
    return body


def wait_restore(task_id, timeout=90):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        _, body = call("GET", f"/api/admin/backup/restores/{task_id}", expect=200)
        last = body
        if body["state"] in ("succeeded", "failed", "rollback_failed"):
            return body
        time.sleep(0.2)
    raise AssertionError(f"restore did not finish: {task_id}, last={last}")


def find_empty_icon_run(runs):
    for run in runs:
        if run["status"] != "success":
            continue
        code, body = call("POST", f"/api/admin/backup/runs/{run['id']}/restore-preview", {"scope": "icons"}, 200)
        content = next(x for x in body["content"] if x["key"] == "icons")
        if body["state"] == "ready" and content["available"] is False:
            dump("preview-empty-icons.json", body)
            assert content["count"] == 0, content
            return run["id"]
    raise AssertionError("no successful backup with zero icons found")


def main():
    login()
    bookmark_id = ensure_bookmark()
    runs_before = call("GET", "/api/admin/backup/runs", expect=200)[1]["items"]
    dump("runs-before.json", runs_before)
    empty_run = find_empty_icon_run(runs_before)
    print("empty-icons PASS", empty_run)

    code, icon_bookmark = request(opener, "PUT", f"/api/admin/bookmarks/{bookmark_id}/icon", PNG_8X8, "image/png")
    assert code == 200, (code, icon_bookmark)
    assert icon_bookmark.get("has_icon") is True, icon_bookmark
    dump("bookmark-with-icon.json", icon_bookmark)
    print("icon-upload PASS")

    run = wait_backup(start_backup()["id"])
    assert run["status"] == "success" and run["size_bytes"] > 0, run
    sha = archive_sha(run)
    dump("backup-with-icon.json", run)
    print("backup PASS", run["id"], sha[:16])

    p_all = preview(run["id"], "all")
    icons_item = next(x for x in p_all["content"] if x["key"] == "icons")
    config_item = next(x for x in p_all["content"] if x["key"] == "config")
    assert icons_item["available"] is True and icons_item["count"] >= 1, icons_item
    assert config_item["available"] is True and config_item["count"] >= 1, config_item
    dump("preview-all.json", p_all)
    print("preview-all PASS", "icons", icons_item["count"], "config", config_item["count"])

    results = []
    for scope in ("all", "bookmarks_layouts", "icons", "config"):
        p = preview(run["id"], scope)
        dump(f"preview-{scope}.json", p)
        task = start_restore(run["id"], p)
        done = wait_restore(task["id"])
        assert done["state"] == "succeeded", done
        assert done["rollback_status"] == "not_needed", done
        assert done["snapshot_id"], done
        assert done["snapshot"]["state"] == "ready", done["snapshot"]
        results.append(done)
        dump(f"task-{scope}.json", done)
        print("restore PASS", scope, done["id"])

    _, tasks = call("GET", "/api/admin/backup/restores?limit=20", expect=200)
    dump("restore-tasks.json", tasks)
    ids = {x["id"] for x in tasks["items"]}
    for done in results:
        assert done["id"] in ids
    scopes = {x["scope"] for x in tasks["items"] if x["state"] == "succeeded"}
    assert {"all", "bookmarks_layouts", "icons", "config"} <= scopes, scopes
    print("restore-list PASS", len(tasks["items"]))

    # 页面刷新等价验证：重新查询同一任务列表，状态与快照字段必须仍存在。
    _, again = call("GET", "/api/admin/backup/restores?limit=20", expect=200)
    assert again["items"] == tasks["items"], "restore list changed between reads"
    assert any(x["snapshot_id"] for x in again["items"])
    print("refresh-query PASS")

    if archive_sha(run) != sha:
        raise AssertionError("archive SHA-256 changed after restores")
    print("archive-unchanged PASS", sha[:16])

    gcode, gbody = request(anonymous, "GET", "/api/admin/backup/restores?limit=20")
    assert gcode == 401, (gcode, gbody)
    gcode2, gbody2 = request(anonymous, "POST", f"/api/admin/backup/runs/{run['id']}/restore-preview", {"scope": "all"})
    assert gcode2 == 401, (gcode2, gbody2)
    dump("guest-denied.json", {"list": gbody, "preview": gbody2})
    print("guest-denied PASS")

    dump("summary.json", {
        "backup_run": run["id"],
        "empty_icon_run": empty_run,
        "scopes": sorted(scopes),
        "restore_tasks": [x["id"] for x in results],
        "archive_sha256": sha,
        "task_count": len(tasks["items"]),
    })
    print("P633 PASS")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:  # noqa: BLE001
        print("P633 FAIL:", exc, file=sys.stderr)
        raise
