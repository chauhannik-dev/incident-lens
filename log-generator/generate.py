import copy
import base64
import json
import os
import random
import time
import uuid
import urllib.request
from pathlib import Path


fixture_dir = Path(__file__).parent / "fixtures"
scenarios = []
for fixture_path in sorted(fixture_dir.glob("*.json")):
    for service_scenario in json.loads(fixture_path.read_text()):
        scenarios.append((fixture_path.stem, service_scenario["service"], service_scenario["events"]))


def vary(event):
    event = copy.deepcopy(event)
    latency_factor = random.uniform(0.8, 1.25)
    for field, value in list(event.items()):
        if not isinstance(value, (int, float)) or isinstance(value, bool):
            continue
        if field in ("threshold_ms", "timeout_ms", "max_connections", "status", "provider_status", "provider_response_code"):
            continue
        if field.endswith(("_ms", "_seconds")) or field in ("duration_ms", "p95_ms"):
            event[field] = max(1, round(value * latency_factor))
        elif field.endswith(("_per_second", "_per_minute")) or field in ("send_rate_per_second", "throughput_per_second"):
            event[field] = max(0, round(value * random.uniform(0.85, 1.15), 2))
        elif field.endswith("_percent"):
            event[field] = round(min(100, max(0, value * random.uniform(0.95, 1.05))), 2)
        elif field.endswith(("_count", "_depth", "_failures", "_accepted", "_delivered", "_bounced", "_deferred", "_sent", "_queued", "_stale", "_processed", "_entries", "_requests", "_connections", "_keys", "_denials", "_conflicts")) or field in ("active_connections", "sequence_gap", "batch_size", "symbols_tracked", "symbols_stale", "contacts_processed", "unposted_entries", "reconciliation_delta", "messages_accepted", "messages_sent", "messages_delivered", "messages_bounced", "messages_deferred", "smtp_messages_accepted", "api_requests_per_second", "auth_failures", "smtp_auth_failures", "denied_requests", "authorized_ip_count", "active_key_count", "active_smtp_key_count", "scopes_count", "daily_quota_remaining", "sends_last_24h", "opens", "clicks", "unsubscribed", "spam_complaints", "template_failures", "rejects", "allowed_requests"):
            jitter = max(1, round(abs(value) * 0.05))
            event[field] = max(0, value + random.randint(-jitter, jitter))
    runtime_profiles = {
        "info": (24, 360, 38, 18, 0.3),
        "warn": (68, 560, 76, 31, 2.4),
        "error": (87, 720, 93, 12, 8.5),
    }
    cpu, memory, workers, request_rate, error_rate = runtime_profiles.get(event.get("level"), runtime_profiles["info"])
    event["cpu_usage_percent"] = max(0, min(100, cpu + random.randint(-6, 6)))
    event["memory_usage_mb"] = max(1, memory + random.randint(-35, 35))
    event["worker_pool_usage_percent"] = max(0, min(100, workers + random.randint(-6, 6)))
    event["request_rate_per_second"] = max(0, round(request_rate * random.uniform(0.8, 1.2), 2))
    event["error_rate_percent"] = round(max(0, error_rate * random.uniform(0.8, 1.2)), 2)
    return event


def push(industry, service, original_event):
    timestamp = str(time.time_ns())
    event = vary(original_event)
    event["request_id"] = str(uuid.uuid4())
    line = json.dumps(event, separators=(",", ":"))
    payload = json.dumps({"streams": [{"stream": {"industry": industry, "service_name": service, "environment": "demo"}, "values": [[timestamp, line]]}]}).encode()
    headers = {"Content-Type": "application/json"}
    if loki_user:
        credentials = base64.b64encode(f"{loki_user}:{loki_api_key}".encode()).decode()
        headers["Authorization"] = f"Basic {credentials}"
    request = urllib.request.Request(
        f"{loki_url}/loki/api/v1/push",
        data=payload,
        headers=headers,
        method="POST",
    )
    urllib.request.urlopen(request, timeout=5).close()


log_interval = max(2.0, float(os.getenv("LOG_INTERVAL_SECONDS", "2")))
loki_url = os.getenv("LOKI_URL", "http://localhost:3100").rstrip("/")
loki_user = os.getenv("LOKI_USER", "")
loki_api_key = os.getenv("LOKI_API_KEY", "")
if bool(loki_user) != bool(loki_api_key):
    raise ValueError("LOKI_USER and LOKI_API_KEY must either both be set or both be empty")
deployed_services = set()
positions = {(industry, service): 0 for industry, service, _ in scenarios}

while True:
    for industry, service, events in scenarios:
        service_key = (industry, service)
        index = positions[service_key]
        if index == 0 and service_key in deployed_services:
            index = 1
        event = events[index]
        try:
            push(industry, service, event)
        except Exception as error:
            print(f"push failed for {industry}/{service}: {error}", flush=True)
            time.sleep(2)
            continue
        print(f"{industry}/{service} {event['level']}: {event['event']}", flush=True)
        if event["event"] == "deployment.completed":
            deployed_services.add(service_key)
        positions[service_key] = (index + 1) % len(events)
        time.sleep(random.uniform(log_interval * 0.75, log_interval * 1.25))
