#!/usr/bin/env python3
"""P6.2 本地/CI 用的最小 WebDAV 测试服务。

这不是产品依赖，也不连接任何云服务。它用 Python 标准库实现
PROPFIND / MKCOL / PUT / GET / HEAD / OPTIONS，供 LocalHub 的 WebDAV
客户端做真实 HTTP 协议验收；文件保存在 P62_WEBDAV_ROOT。
"""
from __future__ import annotations

import argparse
import base64
import hmac
import os
import posixpath
import shutil
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import unquote, urlsplit


def _env(name: str, default: str) -> str:
    value = os.environ.get(name)
    return value if value else default


class WebDAVHandler(BaseHTTPRequestHandler):
    server_version = "LocalHub-P6.2-WebDAV-Test/1.0"
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt: str, *args: object) -> None:
        # 不记录 Authorization；仅记录方法、路径与状态。
        sys.stderr.write("webdav %s %s\n" % (self.command, urlsplit(self.path).path))

    def _authorized(self) -> bool:
        header = self.headers.get("Authorization", "")
        if not header.startswith("Basic "):
            self._unauthorized()
            return False
        try:
            raw = base64.b64decode(header[6:], validate=True).decode("utf-8")
        except Exception:
            self._unauthorized()
            return False
        user, sep, password = raw.partition(":")
        if not sep:
            self._unauthorized()
            return False
        expected_user = self.server.username  # type: ignore[attr-defined]
        expected_password = self.server.password  # type: ignore[attr-defined]
        if not hmac.compare_digest(user, expected_user) or not hmac.compare_digest(password, expected_password):
            self._unauthorized()
            return False
        return True

    def _unauthorized(self) -> None:
        self.send_response(401)
        self.send_header("WWW-Authenticate", 'Basic realm="LocalHub-P6.2-Test"')
        self.send_header("Content-Length", "0")
        self.end_headers()

    def _target(self) -> tuple[str, str]:
        path = unquote(urlsplit(self.path).path)
        clean = posixpath.normpath("/" + path)
        rel = clean.lstrip("/")
        root = self.server.root  # type: ignore[attr-defined]
        target = os.path.realpath(os.path.join(root, *rel.split("/"))) if rel else os.path.realpath(root)
        if os.path.commonpath([root, target]) != root:
            raise ValueError("path escapes root")
        return clean, target

    def _body(self) -> bytes:
        length = int(self.headers.get("Content-Length", "0") or "0")
        if length < 0 or length > (64 << 20):
            raise ValueError("body too large")
        return self.rfile.read(length) if length else b""

    def _handle(self, write: bool = False) -> None:
        if not self._authorized():
            return
        try:
            _, target = self._target()
        except ValueError:
            self.send_error(400)
            return
        method = self.command
        try:
            if method == "OPTIONS":
                self.send_response(200)
                self.send_header("DAV", "1")
                self.send_header("Allow", "OPTIONS, PROPFIND, MKCOL, PUT, GET, HEAD, DELETE")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if method == "PROPFIND":
                self._body()
                if not os.path.exists(target):
                    self.send_error(404)
                    return
                body = (
                    '<?xml version="1.0" encoding="utf-8"?>'
                    '<d:multistatus xmlns:d="DAV:"><d:response><d:href>'
                    + urlsplit(self.path).path
                    + "</d:href><d:propstat><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>"
                ).encode("utf-8")
                self.send_response(207)
                self.send_header("Content-Type", "application/xml; charset=utf-8")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if method == "MKCOL":
                if os.path.exists(target):
                    self.send_error(405)
                    return
                parent = os.path.dirname(target)
                if not os.path.isdir(parent):
                    self.send_error(409)
                    return
                os.mkdir(target, 0o750)
                self.send_response(201)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if method == "PUT":
                body = self._body()
                parent = os.path.dirname(target)
                if not os.path.isdir(parent):
                    self.send_error(409)
                    return
                if os.path.isdir(target):
                    self.send_error(405)
                    return
                with open(target, "wb") as handle:
                    handle.write(body)
                delay = float(getattr(self.server, "put_delay", 0) or 0)
                if delay > 0:
                    time.sleep(delay)
                self.send_response(201)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if method in ("GET", "HEAD"):
                if not os.path.isfile(target):
                    self.send_error(404)
                    return
                size = os.path.getsize(target)
                self.send_response(200)
                self.send_header("Content-Type", "application/gzip")
                self.send_header("Content-Length", str(size))
                self.end_headers()
                if method == "GET":
                    with open(target, "rb") as handle:
                        shutil.copyfileobj(handle, self.wfile)
                return
            if method == "DELETE":
                if not os.path.exists(target):
                    self.send_error(404)
                    return
                if os.path.isdir(target):
                    self.send_error(405)
                    return
                os.remove(target)
                self.send_response(204)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            self.send_error(405)
        except ValueError:
            self.send_error(413)
        except Exception:
            self.send_error(500)

    def do_OPTIONS(self) -> None:
        self._handle()

    def do_PROPFIND(self) -> None:
        self._handle()

    def do_MKCOL(self) -> None:
        self._handle(write=True)

    def do_PUT(self) -> None:
        self._handle(write=True)

    def do_GET(self) -> None:
        self._handle()

    def do_HEAD(self) -> None:
        self._handle()

    def do_DELETE(self) -> None:
        self._handle(write=True)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", default=_env("P62_WEBDAV_ROOT", "/data/webdav"))
    parser.add_argument("--port", type=int, default=int(_env("P62_WEBDAV_PORT", "18094")))
    parser.add_argument("--user", default=_env("P62_WEBDAV_USER", "nas"))
    parser.add_argument("--password", default=_env("P62_WEBDAV_PASSWORD", "P62-WebDAV-Passw0rd!"))
    parser.add_argument("--put-delay", type=float, default=float(_env("P62_WEBDAV_PUT_DELAY", "0")))
    args = parser.parse_args()
    root = os.path.realpath(args.root)
    os.makedirs(root, exist_ok=True)
    server = ThreadingHTTPServer(("0.0.0.0", args.port), WebDAVHandler)
    server.root = root  # type: ignore[attr-defined]
    server.username = args.user  # type: ignore[attr-defined]
    server.password = args.password  # type: ignore[attr-defined]
    server.put_delay = args.put_delay  # type: ignore[attr-defined]
    print(f"P6.2 WebDAV test server listening on :{args.port}, root={root}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
