#!/usr/bin/env python3
"""P7 Settings smoke: health, admin auth, settings read APIs and guest boundaries."""
import http.cookiejar
import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("P7_BASE", "http://127.0.0.1:18095").rstrip("/")
USER = os.environ.get("LOCALHUB_ADMIN_USERNAME", "admin")
PASSWORD = os.environ.get("LOCALHUB_ADMIN_PASSWORD", "")
ARTIFACT_DIR = os.environ.get("P7_ARTIFACT_DIR", "ci-artifacts/p7")
SUMMARY = []


def record(name, detail):
    line = f"{name} {detail}".rstrip()
    SUMMARY.append(line)
    print(line)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def request(opener, method, path, payload=None, expected=200):
    data = None
    headers = {}
    if payload is not None:
        data = json.dumps(payload).encode()
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    try:
        with opener.open(req, timeout=8) as response:
            body = response.read()
            status = response.status
    except urllib.error.HTTPError as error:
        body = error.read()
        status = error.code
    if status != expected:
        raise AssertionError(f"{method} {path}: expected {expected}, got {status}: {body[:400]!r}")
    if not body:
        return None
    return json.loads(body)


def main():
    if not PASSWORD:
        raise SystemExit("LOCALHUB_ADMIN_PASSWORD is required")
    jar = http.cookiejar.CookieJar()
    admin = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    guest = urllib.request.build_opener(NoRedirect)

    health = request(guest, "GET", "/health")
    assert health["status"] == "ok", health
    assert health["database"]["status"] == "ok", health
    assert health["data"]["writable"] is True, health
    record("health", f"{health['version']} db={health['database']['schema_version']}")

    login = request(admin, "POST", "/api/auth/login", {"username": USER, "password": PASSWORD})
    assert login["ok"] is True and login["role"] == "admin", login
    record("login", login["role"])

    status = request(admin, "GET", "/api/auth/status")
    assert status["authenticated"] is True and status["role"] == "admin", status
    record("auth-status", status["role"])

    who = request(admin, "GET", "/api/admin/whoami")
    assert who["username"] == USER, who
    record("whoami", who["username"])

    targets = request(admin, "GET", "/api/admin/network/targets")
    keys = [item["key"] for item in targets["targets"]]
    assert set(keys) == {"router", "bypass_router", "nas"}, targets
    record("network-targets", ",".join(keys))

    network = request(admin, "GET", "/api/admin/network/results")
    assert isinstance(network.get("targets"), list), network
    record("network-results", str(len(network["targets"])))

    docker = request(admin, "GET", "/api/admin/docker/status")
    assert docker["status"] in {"connected", "not_connected", "connection_failed", "permission_denied", "service_unavailable", "unknown"}, docker
    assert docker["read_only"] is True, docker
    record("docker-status", docker["status"])

    overview = request(admin, "GET", "/api/admin/backup/overview")
    assert isinstance(overview["settings"]["retention"], int), overview
    assert "webdav" in overview and "directory" in overview, overview
    record("backup-overview", f"retention={overview['settings']['retention']} webdav={overview['webdav']['state']}")

    restores = request(admin, "GET", "/api/admin/backup/restores")
    assert isinstance(restores.get("items"), list), restores
    record("restore-tasks", str(len(restores["items"])))

    # 访客必须被管理接口拒绝；页面本身仍可公开读取。
    for path in ("/api/admin/network/targets", "/api/admin/docker/status", "/api/admin/backup/overview"):
        try:
            request(guest, "GET", path, expected=401)
        except AssertionError:
            raise AssertionError(f"guest must not access {path}")
    record("guest-denied", "network,docker,backup")

    request(admin, "POST", "/api/auth/logout", {})
    after = request(admin, "GET", "/api/auth/status")
    assert after["authenticated"] is False, after
    record("logout", "guest")

    os.makedirs(ARTIFACT_DIR, exist_ok=True)
    with open(os.path.join(ARTIFACT_DIR, "p7-summary.txt"), "w", encoding="utf-8") as handle:
        handle.write("\n".join(SUMMARY) + "\nP7 PASS\n")
    print("P7 PASS")


if __name__ == "__main__":
    main()
