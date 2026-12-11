import os
import shutil
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import httpx

from noti import InAppOverrides, Noti, NotificationContent


class FatalStep(Exception):
    pass


def assert_true(condition, message):
    if not condition:
        raise AssertionError(message)


def assert_equal(actual, expected, label):
    if actual != expected:
        raise AssertionError(f"{label}: expected {expected!r}, got {actual!r}")


def find_free_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def run_ok(args, cwd=None, env=None, timeout=180):
    result = subprocess.run(
        args,
        cwd=cwd,
        env=env,
        text=True,
        capture_output=True,
        timeout=timeout,
    )
    if result.returncode != 0:
        raise AssertionError(
            f"{args[0]} exited {result.returncode}: stdout={result.stdout.strip()!r} stderr={result.stderr.strip()!r}"
        )
    return result


def main():
    repo_root = Path(__file__).resolve().parents[3]
    server_dir = repo_root / "server"
    failures = []
    temp_dirs = []
    state = {}

    def step(name, run, fatal=False):
        try:
            result = run()
            print(f"[e2e] ok {name}", flush=True)
            return result
        except FatalStep:
            raise
        except Exception as exc:
            failures.append(name)
            print(f"[e2e] FAIL {name}: {exc}", flush=True)
            if fatal:
                raise FatalStep(name)
            return None

    def teardown():
        problems = []
        client = state.get("client")
        if client is not None:
            try:
                client.close()
            except Exception as exc:
                problems.append(str(exc))
        process = state.get("process")
        if process is not None and process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
        log_file = state.get("log_file")
        if log_file is not None:
            try:
                log_file.close()
            except Exception as exc:
                problems.append(str(exc))
        container = state.get("container")
        if container:
            result = subprocess.run(
                ["docker", "rm", "-f", container],
                cwd=repo_root,
                text=True,
                capture_output=True,
                timeout=120,
            )
            if result.returncode != 0:
                problems.append(f"docker rm -f {container} exited {result.returncode}: {result.stderr.strip()}")
        for directory in reversed(temp_dirs):
            try:
                shutil.rmtree(directory)
            except Exception as exc:
                problems.append(str(exc))
        if problems:
            failures.append("teardown")
            print(f"[e2e] FAIL teardown: {'; '.join(problems)}", flush=True)
            return
        print("[e2e] teardown done", flush=True)

    try:
        def free_ports():
            pg_port = find_free_port()
            http_port = find_free_port()
            while http_port == pg_port:
                http_port = find_free_port()
            state["pg_port"] = pg_port
            state["http_port"] = http_port

        step("free-port", free_ports, fatal=True)

        def build_go():
            temp_root = Path(tempfile.mkdtemp(prefix="noti-py-e2e-"))
            temp_dirs.append(temp_root)
            state["temp_root"] = temp_root
            binary = temp_root / "noti-e2e"
            state["binary"] = binary
            run_ok(
                ["go", "build", "-mod=vendor", "-o", str(binary), "./cmd/noti"],
                cwd=server_dir,
                timeout=600,
            )

        step("build-go", build_go, fatal=True)

        def start_pg():
            pg_port = state["pg_port"]
            container = f"noti-py-e2e-pg-{os.getpid()}"
            state["container"] = container
            run_ok(
                [
                    "docker",
                    "run",
                    "-d",
                    "--name",
                    container,
                    "-e",
                    "POSTGRES_USER=noti",
                    "-e",
                    "POSTGRES_PASSWORD=noti",
                    "-e",
                    "POSTGRES_DB=noti",
                    "-p",
                    f"127.0.0.1:{pg_port}:5432",
                    "postgres:16-alpine",
                ],
                cwd=repo_root,
                timeout=300,
            )
            deadline = time.monotonic() + 60
            ready = False
            while time.monotonic() < deadline:
                result = subprocess.run(
                    ["docker", "exec", container, "pg_isready", "-U", "noti"],
                    cwd=repo_root,
                    text=True,
                    capture_output=True,
                    timeout=30,
                )
                if result.returncode == 0:
                    ready = True
                    break
                time.sleep(0.5)
            assert_true(ready, "postgres did not become ready within 60s")
            deadline = time.monotonic() + 60
            answered = False
            last = ""
            while time.monotonic() < deadline:
                result = subprocess.run(
                    ["docker", "exec", container, "psql", "-U", "noti", "-d", "noti", "-tAc", "SELECT 1"],
                    cwd=repo_root,
                    text=True,
                    capture_output=True,
                    timeout=30,
                )
                last = f"code={result.returncode} stdout={result.stdout.strip()!r} stderr={result.stderr.strip()!r}"
                if result.returncode == 0 and result.stdout.strip() == "1":
                    answered = True
                    break
                time.sleep(0.5)
            assert_true(answered, f"postgres did not answer SELECT 1 within 60s: {last}")

        step("pg-start", start_pg, fatal=True)

        pg_port = state["pg_port"]
        http_port = state["http_port"]
        base_url = f"http://127.0.0.1:{http_port}"
        state["base_url"] = base_url
        server_env = dict(os.environ)
        server_env.update(
            {
                "NOTI_DATABASE_URL": f"postgres://noti:noti@127.0.0.1:{pg_port}/noti?sslmode=disable",
                "NOTI_ENV": "dev",
                "NOTI_SAT_SECRET": "e2e-secret",
                "NOTI_HTTP_ADDR": f"127.0.0.1:{http_port}",
            }
        )
        state["server_env"] = server_env

        def migrate():
            result = run_ok([str(state["binary"]), "migrate"], cwd=repo_root, env=server_env)
            assert_true("migrations applied" in result.stdout, f"migrate stdout missing migrations applied: {result.stdout.strip()!r}")

        step("migrate", migrate, fatal=True)

        def init_project():
            workdir = Path(tempfile.mkdtemp(prefix="noti-py-e2e-work-"))
            temp_dirs.append(workdir)
            state["workdir"] = workdir
            result = run_ok(
                [str(state["binary"]), "init", "--project-slug", "e2e", "--project-name", "E2E"],
                cwd=workdir,
                env=server_env,
            )
            assert_true((workdir / "noti.yaml").is_file(), "starter noti.yaml missing after init")
            matches = [line.strip() for line in result.stdout.splitlines() if line.strip().startswith("ns_live_")]
            assert_equal(len(matches), 1, "init ns_live_ line count")
            state["api_key"] = matches[0]

        step("init", init_project, fatal=True)

        def apply_project():
            apply_path = state["workdir"] / "apply.yaml"
            apply_path.write_text(
                "projects:\n  - slug: e2e\n    name: E2E\n",
                encoding="utf-8",
            )
            result = run_ok(
                [str(state["binary"]), "apply", "-f", "apply.yaml"],
                cwd=state["workdir"],
                env=server_env,
            )
            output = f"{result.stdout}\n{result.stderr}"
            assert_true("project e2e: unchanged" in output, f"apply output missing project unchanged: {output.strip()!r}")

        step("apply", apply_project)

        def create_topic():
            topic_result = run_ok(
                [str(state["binary"]), "topic", "create", "--project", "e2e", "--name", "Announcements", "--slug", "announcements"],
                cwd=state["workdir"],
                env=server_env,
            )
            assert_true("created topic announcements" in topic_result.stdout, f"topic create output missing created topic: {topic_result.stdout.strip()!r}")

        step("topic-create", create_topic)

        def serve():
            log_file = open(state["temp_root"] / "serve.log", "w", encoding="utf-8")
            state["log_file"] = log_file
            process = subprocess.Popen(
                [str(state["binary"]), "serve"],
                cwd=state["workdir"],
                env=server_env,
                stdout=log_file,
                stderr=subprocess.STDOUT,
                text=True,
            )
            state["process"] = process
            deadline = time.monotonic() + 30
            while time.monotonic() < deadline:
                if process.poll() is not None:
                    log_file.flush()
                    tail = (state["temp_root"] / "serve.log").read_text(encoding="utf-8", errors="replace")[-2000:]
                    raise AssertionError(f"serve exited early with code {process.returncode}: {tail.strip()!r}")
                try:
                    with httpx.Client(trust_env=False, timeout=2.0) as http:
                        response = http.get(f"{base_url}/healthz")
                    if response.status_code == 200:
                        return
                except httpx.HTTPError:
                    pass
                time.sleep(0.25)
            raise AssertionError("serve did not answer healthz within 30s")

        step("serve", serve, fatal=True)

        def upsert_subscriber():
            client = Noti(state["api_key"], base_url)
            state["client"] = client
            subscriber = client.subscribers.upsert(
                external_id="e2e-user",
                first_name="E2E",
                email="e2e@example.com",
            )
            assert_equal(subscriber.external_id, "e2e-user", "subscriber external_id")
            assert_equal(subscriber.first_name, "E2E", "subscriber first_name")
            state["subscriber"] = subscriber

        step("upsert-subscriber", upsert_subscriber)

        def register_device():
            assert_true("client" in state, "register-device requires a client from upsert-subscriber")
            device = state["client"].devices.register(
                platform="web",
                push_token="ExponentPushToken[e2e-token]",
                subscriber_external_id="e2e-user",
            )
            assert_equal(device.push_token, "ExponentPushToken[e2e-token]", "device push_token")
            state["device"] = device

        step("register-device", register_device)

        def send_notification():
            assert_true("client" in state, "send-notification requires a client from upsert-subscriber")
            sent = state["client"].notifications.send(
                subscriber_external_id="e2e-user",
                channels=["in_app"],
                content=NotificationContent(
                    title="Hello {{subscriber.first_name}}",
                    body="E2E body",
                    data_payload={"k": "v"},
                ),
                in_app=InAppOverrides(category="info"),
            )
            assert_true(isinstance(sent.id, str) and len(sent.id) > 0, "sent notification id empty")
            state["sent"] = sent

        step("send-notification", send_notification)

        def await_completion():
            assert_true("client" in state and "sent" in state, "await-completion requires sent notification")
            detail = None
            deadline = time.monotonic() + 30
            while time.monotonic() < deadline:
                detail = state["client"].notifications.get(state["sent"].id)
                if detail.status == "completed":
                    break
                time.sleep(0.25)
            assert_true(detail is not None, "notification detail was never fetched")
            assert_equal(detail.status, "completed", "notification status")
            assert_equal(detail.delivery_summary.delivered, 1, "delivery_summary delivered")
            assert_equal(len(detail.deliveries), 1, "deliveries length")
            assert_equal(detail.deliveries[0].status, "delivered", "delivery status")
            assert_equal(detail.deliveries[0].channel, "in_app", "delivery channel")
            assert_equal(detail.title, "Hello E2E", "notification title")

        step("await-completion", await_completion)

        def create_session():
            assert_true("client" in state, "create-session requires a client from upsert-subscriber")
            session = state["client"].in_app.create_session(subscriber_external_id="e2e-user")
            assert_true(session.access_token.startswith("ns_sat_"), "session access token prefix wrong")
            assert_true(session.refresh_token.startswith("ns_srt_"), "session refresh token prefix wrong")
            state["session"] = session

        step("create-session", create_session)

        def feed_check():
            assert_true("sent" in state and "session" in state, "feed-check requires sent notification and session")
            with httpx.Client(trust_env=False, timeout=10.0) as http:
                response = http.get(
                    f"{base_url}/api/v1/in-app",
                    headers={"Authorization": f"Bearer {state['session'].access_token}"},
                )
            assert_equal(response.status_code, 200, "feed status")
            body = response.json()
            items = body.get("data") or []
            found = [
                item
                for item in items
                if item.get("notification") == state["sent"].id and item.get("title") == "Hello E2E"
            ]
            assert_true(len(found) == 1, f"feed does not contain sent notification exactly once: {items!r}")

        step("feed-check", feed_check)
    except FatalStep:
        pass
    except Exception as exc:
        failures.append("fatal")
        print(f"[e2e] FAIL fatal: {exc}", flush=True)
    finally:
        teardown()
    if failures:
        print(f"[e2e] FAILURES: {', '.join(failures)}", flush=True)
        return 1
    print("[e2e] ALL PASS", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
