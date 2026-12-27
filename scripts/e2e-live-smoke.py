#!/usr/bin/env python3
"""Live E2E smoke test script for Panel Demo + Test environments.

Usage:
  PANEL_DEMO_URL=http://94.16.105.240 \
  PANEL_TEST_URL=http://94.16.105.240:28888 \
  PANEL_TEST_USER=admin \
  PANEL_TEST_PASS=your_password \
  python scripts/e2e-live-smoke.py
"""
import http.cookiejar
import json
import os
import sys
import urllib.error
import urllib.request


def make_client():
    cj = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))

    def req(method, url, body=None):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json"} if body is not None else {}
        r = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            resp = opener.open(r, timeout=15)
            raw = resp.read().decode("utf-8", "replace")
            try:
                return resp.status, json.loads(raw)
            except Exception:
                return resp.status, raw
        except urllib.error.HTTPError as e:
            raw = e.read().decode("utf-8", "replace")
            try:
                return e.code, json.loads(raw)
            except Exception:
                return e.code, raw

    return req


def main():
    demo_url = os.environ.get("PANEL_DEMO_URL", "").rstrip("/")
    test_url = os.environ.get("PANEL_TEST_URL", "").rstrip("/")
    test_user = os.environ.get("PANEL_TEST_USER", "admin")
    test_pass = os.environ.get("PANEL_TEST_PASS", "")
    demo_pass = os.environ.get("PANEL_DEMO_PASS", "DemoPanel123!")

    results = []

    def check(name, ok, detail=""):
        results.append((name, ok, detail))
        print(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" -> {detail}" if detail else ""))

    if demo_url:
        print(f"=== DEMO ({demo_url}) ===")
        d = make_client()
        st, res = d("GET", f"{demo_url}/api/v1/public/demo-info")
        check("demo info", st == 200 and res.get("data", {}).get("enabled") is True, f"HTTP {st}")
        st, _ = d("POST", f"{demo_url}/api/v1/auth/login", {"username": "admin", "password": "wrong"})
        check("demo blocks admin", st == 403, f"HTTP {st}")
        st, _ = d("POST", f"{demo_url}/api/v1/auth/login", {"username": "demo", "password": demo_pass})
        check("demo login", st == 200, f"HTTP {st}")
        for m, p in [
            ("GET", "/api/v1/plugins"),
            ("GET", "/api/v1/zerotrust/policies"),
            ("GET", "/api/v1/pve/clusters"),
            ("GET", "/api/v1/ai/gateway/keys"),
            ("GET", "/api/v1/disks/pools"),
        ]:
            st, _ = d(m, demo_url + p)
            check(f"demo guard {m} {p}", st == 403, f"HTTP {st}")

    if test_url and test_pass:
        print(f"\n=== TEST ({test_url}) ===")
        t = make_client()
        t("GET", f"{test_url}/entrance/panel")
        st, _ = t("POST", f"{test_url}/api/v1/auth/login", {"username": test_user, "password": test_pass})
        check("test login", st == 200, f"HTTP {st}")
        st, res = t("GET", f"{test_url}/api/v1/health")
        check("health + bg_panics=0", st == 200 and res.get("data", {}).get("bg_panics", 0) == 0, f"HTTP {st}")
        for p in [
            "/api/v1/plugins",
            "/api/v1/zerotrust/policies",
            "/api/v1/zerotrust/tunnels",
            "/api/v1/disks/pools",
            "/api/v1/pve/clusters",
            "/api/v1/ai/infra/status",
            "/api/v1/ai/gateway/keys",
            "/api/v1/system/openapi.yaml",
            "/api/v1/apps/templates",
        ]:
            st, _ = t("GET", test_url + p)
            check(f"test GET {p}", st == 200, f"HTTP {st}")
        st, res = t("POST", f"{test_url}/api/v1/waf/l7/test", {
            "config": {"enabled": True, "mode": "block", "sqli": True, "xss": True, "path_traversal": True},
            "uri": "/items",
            "query": "id=1 UNION SELECT * FROM users",
            "user_agent": "curl",
        })
        check("test L7 WAF SQLi detect", st == 200 and res.get("data", {}).get("matched") is True, f"HTTP {st}")
        st, _ = t("POST", f"{test_url}/api/v1/fleet/latency/probe")
        check("test P0 latency probe", st == 200, f"HTTP {st}")

    failed = [r for r in results if not r[1]]
    print(f"\nSUMMARY: {len(results)-len(failed)}/{len(results)} passed, {len(failed)} failed")
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
