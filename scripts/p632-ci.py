#!/usr/bin/env python3
"""P6.3.2 恢复执行验收：通过真实 HTTP API 恢复真实备份，不使用 mock 返回值。

覆盖：
- all 恢复成功、恢复前快照 ready、原始归档 SHA-256 前后不变；
- bookmarks_layouts 选择性恢复，未选择的必要配置保持不变；
- 真实 SQLite 触发器制造数据库写入失败，任务 failed 且按恢复前快照回滚；
- 失败后首页、书签读取和健康检查仍可用。

运行环境变量：
  P632_BASE            服务地址，默认 http://127.0.0.1:18093
  P632_DATA_DIR        Compose 挂载的数据目录（宿主机绝对路径）
  LOCALHUB_ADMIN_PASSWORD  首次初始化管理员密码
  P632_ARTIFACT_DIR    证据输出目录
"""
import hashlib
import json
import os
import sqlite3
import sys
import time
import urllib.error
import urllib.request
from http.cookiejar import CookieJar
from pathlib import Path

BASE = os.environ.get("P632_BASE", "http://127.0.0.1:18093")
PASSWORD = os.environ["LOCALHUB_ADMIN_PASSWORD"]
DATA_DIR = Path(os.environ["P632_DATA_DIR"]).resolve()
OUT = Path(os.environ.get("P632_ARTIFACT_DIR", "ci-artifacts/p632")).resolve()
OUT.mkdir(parents=True, exist_ok=True)
DB_PATH = DATA_DIR / "localhub.db"
jar = CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

SMOKE_NAME = "P632 Smoke Bookmark"
PRESERVED_ROUTER = "p632-selective.local"
ROLLBACK_ANCHOR = "P632 Rollback Anchor"
TRIGGER = "p632_real_write_failure"


def call(method, path, body=None, expect=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with opener.open(req, timeout=30) as resp:
            code, payload = resp.status, resp.read()
    except urllib.error.HTTPError as exc:
        code, payload = exc.code, exc.read()
    try:
        parsed = json.loads(payload) if payload else None
    except json.JSONDecodeError:
        parsed = payload.decode(errors="replace")
    if expect is not None and code != expect:
        raise AssertionError(f"{method} {path} HTTP {code}: {parsed}")
    return code, parsed


def dump(name, obj):
    (OUT / name).write_text(json.dumps(obj, ensure_ascii=False, indent=2) + "\n")
    print(name, "written")


def login():
    code, body = call("POST", "/api/auth/login", {"username": "admin", "password": PASSWORD}, 200)
    assert body.get("role") == "admin", body
    print("login PASS")


def bookmarks():
    code, body = call("GET", "/api/bookmarks", expect=200)
    return body["items"]


def ensure_bookmark():
    items = bookmarks()
    if items:
        return items[0]["id"]
    code, body = call("POST", "/api/admin/bookmarks", {
        "name": SMOKE_NAME,
        "lan_url": "http://p632.local",
        "visibility": "public",
        "enabled": True,
    }, 201)
    return body["id"]


def ensure_layout(bookmark_id):
    code, body = call("GET", "/api/bookmarks/layout", expect=200)
    if body.get("desktop") and body.get("mobile"):
        return body
    layout = {
        "desktop": [{"id": bookmark_id, "position": 0, "size": "large"}],
        "mobile": [{"id": bookmark_id, "position": 0, "size": "small"}],
    }
    code, saved = call("PUT", "/api/admin/bookmarks/layout", layout, 200)
    return saved


def update_bookmark_name(bookmark_id, name):
    call("PUT", f"/api/admin/bookmarks/{bookmark_id}", {"name": name}, 200)


def wait_backup(run_id, timeout=90):
    deadline = time.time() + timeout
    while time.time() < deadline:
        code, body = call("GET", "/api/admin/backup/runs", expect=200)
        for item in body["items"]:
            if item["id"] == run_id:
                if item["status"] in ("success", "failed"):
                    return item
                break
        time.sleep(0.3)
    raise AssertionError("backup did not finish: " + run_id)


def archive_sha(run):
    path = DATA_DIR / "backups" / run["file_name"]
    assert path.exists(), path
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    digest = h.hexdigest()
    assert digest == run["sha256"], (digest, run["sha256"])
    return digest


def wait_restore(task_id, timeout=90):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        code, body = call("GET", f"/api/admin/backup/restores/{task_id}", expect=200)
        last = body
        if body["state"] in ("succeeded", "failed", "rollback_failed"):
            return body
        time.sleep(0.3)
    raise AssertionError(f"restore did not finish: {task_id}, last={last}")


def preview(run_id, scope):
    code, body = call("POST", f"/api/admin/backup/runs/{run_id}/restore-preview", {"scope": scope}, 200)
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


def data_state(run, sha):
    conn = sqlite3.connect(DB_PATH)
    try:
        router = conn.execute("SELECT address FROM network_targets WHERE target_key='router'").fetchone()[0]
        triggers = [r[0] for r in conn.execute("SELECT name FROM sqlite_master WHERE type='trigger' ORDER BY name")]
        layouts = [dict(device=r[0], bookmark_id=r[1], position=r[2], size=r[3]) for r in conn.execute(
            "SELECT device, bookmark_id, position, size FROM bookmark_layouts ORDER BY device, position")]
    finally:
        conn.close()
    code, layout = call("GET", "/api/bookmarks/layout", expect=200)
    return {
        "bookmarks": bookmarks(),
        "layout_api": layout,
        "layout_rows": layouts,
        "router": router,
        "triggers": triggers,
        "backup_run": run["id"],
        "archive_sha256": archive_sha(run),
        "archive_sha256_unchanged": archive_sha(run) == sha,
    }


def sqlite_write(statement):
    conn = sqlite3.connect(DB_PATH, timeout=20)
    try:
        conn.execute(statement)
        conn.commit()
    finally:
        conn.close()


def start_backup():
    # 服务启动时中断恢复收尾在后台进行，完成前写入型入口返回 409。
    for _ in range(20):
        code, run = call("POST", "/api/admin/backup/run", {})
        if code == 202:
            return run
        if code != 409:
            raise AssertionError(f"POST /api/admin/backup/run HTTP {code}: {run}")
        time.sleep(0.5)
    raise AssertionError("启动中断恢复收尾未在 10 秒内完成，备份仍被拒绝")


def main():
    login()
    bookmark_id = ensure_bookmark()
    ensure_layout(bookmark_id)
    original = next(x for x in bookmarks() if x["id"] == bookmark_id)["name"]
    dump("before.json", {"bookmark_id": bookmark_id, "bookmarks": bookmarks()})

    run = wait_backup(start_backup()["id"])
    assert run["status"] == "success", run
    sha_before = archive_sha(run)
    dump("after-backup.json", data_state(run, sha_before))
    print("backup PASS", run["id"], sha_before[:16])

    # 一、全部恢复：修改书签和必要配置后恢复，二者都应回到备份状态。
    update_bookmark_name(bookmark_id, "P632 Mutated Before All")
    sqlite_write("UPDATE network_targets SET address='p632-mutated.local' WHERE target_key='router'")
    p_all = preview(run["id"], "all")
    dump("preview-all.json", p_all)
    task_all = start_restore(run["id"], p_all)
    done_all = wait_restore(task_all["id"])
    dump("task-all.json", done_all)
    assert done_all["state"] == "succeeded", done_all
    assert done_all["snapshot"]["state"] == "ready", done_all
    assert done_all["snapshot"]["size_bytes"] > 0, done_all
    current = next(x for x in bookmarks() if x["id"] == bookmark_id)["name"]
    assert current == original, (current, original)
    conn = sqlite3.connect(DB_PATH)
    router = conn.execute("SELECT address FROM network_targets WHERE target_key='router'").fetchone()[0]
    conn.close()
    assert router != "p632-mutated.local", router
    assert archive_sha(run) == sha_before, "原始归档在恢复后发生变化"
    dump("after-all.json", data_state(run, sha_before))
    print("restore all PASS", task_all["id"])

    # 二、书签与布局选择性恢复：未选择的必要配置必须保持恢复前的值。
    update_bookmark_name(bookmark_id, "P632 Mutated Before Selective")
    sqlite_write(f"UPDATE network_targets SET address='{PRESERVED_ROUTER}' WHERE target_key='router'")
    p_select = preview(run["id"], "bookmarks_layouts")
    dump("preview-bookmarks-layouts.json", p_select)
    assert p_select["selected"] == ["database", "bookmarks", "layouts"], p_select["selected"]
    task_select = start_restore(run["id"], p_select)
    done_select = wait_restore(task_select["id"])
    dump("task-bookmarks-layouts.json", done_select)
    assert done_select["state"] == "succeeded", done_select
    current = next(x for x in bookmarks() if x["id"] == bookmark_id)["name"]
    assert current == original, (current, original)
    conn = sqlite3.connect(DB_PATH)
    router = conn.execute("SELECT address FROM network_targets WHERE target_key='router'").fetchone()[0]
    conn.close()
    assert router == PRESERVED_ROUTER, router
    assert archive_sha(run) == sha_before, "选择性恢复后原始归档发生变化"
    dump("after-selective.json", data_state(run, sha_before))
    print("restore bookmarks_layouts PASS", task_select["id"])

    # 三、真实数据库写入失败：用 SQLite 触发器 abort 备份书签写入，任务必须失败并回滚。
    update_bookmark_name(bookmark_id, ROLLBACK_ANCHOR)
    sqlite_write(f"""CREATE TRIGGER {TRIGGER}
        BEFORE INSERT ON bookmarks WHEN NEW.name='{original}'
        BEGIN SELECT RAISE(ABORT,'p632 real restore write failure'); END""")
    p_fail = preview(run["id"], "bookmarks_layouts")
    dump("preview-rollback.json", p_fail)
    task_fail = start_restore(run["id"], p_fail)
    done_fail = wait_restore(task_fail["id"])
    dump("task-rollback.json", done_fail)
    assert done_fail["state"] == "failed", done_fail
    assert done_fail["rollback_status"] == "success", done_fail
    assert "p632 real restore write failure" in done_fail["error"], done_fail
    assert done_fail["snapshot"]["state"] == "ready", done_fail
    current = next(x for x in bookmarks() if x["id"] == bookmark_id)["name"]
    assert current == ROLLBACK_ANCHOR, current
    conn = sqlite3.connect(DB_PATH)
    router = conn.execute("SELECT address FROM network_targets WHERE target_key='router'").fetchone()[0]
    trigger = conn.execute("SELECT name FROM sqlite_master WHERE type='trigger' AND name=?", (TRIGGER,)).fetchone()
    conn.close()
    assert router == PRESERVED_ROUTER, router
    assert trigger is not None, "故障触发器应保留在恢复前快照中"
    assert archive_sha(run) == sha_before, "失败回滚后原始归档发生变化"
    snapshot_dir = DATA_DIR / "restore-snapshots" / done_fail["snapshot"]["task_id"]
    assert (snapshot_dir / "manifest.json").exists(), snapshot_dir
    dump("after-rollback.json", data_state(run, sha_before))
    sqlite_write(f"DROP TRIGGER IF EXISTS {TRIGGER}")
    print("restore failure + rollback PASS", task_fail["id"])

    # 四、失败后读取路径仍可用，任务历史持久化可查。
    code, health = call("GET", "/health", expect=200)
    dump("health.json", health)
    code, page = call("GET", "/api/bookmarks", expect=200)
    assert any(x["id"] == bookmark_id for x in page["items"]), page
    code, tasks = call("GET", "/api/admin/backup/restores", expect=200)
    ids = {x["id"]: x["state"] for x in tasks["items"]}
    assert ids.get(task_all["id"]) == "succeeded", ids
    assert ids.get(task_select["id"]) == "succeeded", ids
    assert ids.get(task_fail["id"]) == "failed", ids
    dump("restores.json", tasks)
    dump("summary.json", {
        "backup_run": run["id"],
        "archive_sha256": sha_before,
        "all_task": task_all["id"],
        "selective_task": task_select["id"],
        "rollback_task": task_fail["id"],
        "rollback_result": done_fail["rollback_status"],
        "bookmark_after": current,
        "router_after": router,
        "health_status": code,
    })
    print("health/read/state persistence PASS")


def restart_check():
    login()
    code, health = call("GET", "/health", expect=200)
    assert health["status"] == "ok", health
    code, tasks = call("GET", "/api/admin/backup/restores", expect=200)
    terminal = [x for x in tasks["items"] if x["state"] in ("succeeded", "failed", "rollback_failed")]
    assert len(terminal) >= 3, tasks
    dump("restart-status.json", {"health": health, "tasks": tasks})
    print("restart task state persistence PASS", len(terminal))


if __name__ == "__main__":
    try:
        if len(sys.argv) > 1 and sys.argv[1] == "restart-check":
            restart_check()
        else:
            main()
    except Exception as exc:
        print("FAIL:", exc, file=sys.stderr)
        raise
