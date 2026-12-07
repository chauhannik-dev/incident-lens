import copy
import json
import os
import random
import time
import uuid
import urllib.request


scenarios = [
    (
        "checkout-api",
        [
            {"level": "info", "event": "deployment.completed", "message": "deployment completed", "version": "2026.12.07-rc2", "replicas": 4, "duration_ms": 82},
            {"level": "info", "event": "checkout.completed", "message": "GET /api/checkout completed", "route": "/api/checkout", "status": 200, "duration_ms": 82, "db_query_ms": 34},
            {"level": "warn", "event": "payment_db.pool_wait", "message": "payment database connection wait is elevated", "active_connections": 47, "max_connections": 50, "pool_wait_ms": 940, "duration_ms": 1034},
            {"level": "error", "event": "payment_db.acquire_timeout", "message": "timed out waiting for a payment database connection", "active_connections": 50, "max_connections": 50, "pool_wait_ms": 3000, "duration_ms": 3000},
            {"level": "error", "event": "checkout.failed", "message": "checkout request failed because payment authorization timed out", "route": "/api/checkout", "status": 503, "duration_ms": 3018, "dependency": "payment-db"},
            {"level": "warn", "event": "checkout.latency_high", "message": "checkout latency exceeded the service objective", "p95_ms": 2410, "threshold_ms": 800, "duration_ms": 2410},
            {"level": "error", "event": "payment_db.query_timeout", "message": "payment authorization query exceeded deadline", "duration_ms": 3000, "pool_wait_ms": 2870},
            {"level": "info", "event": "payment_db.pool_recovered", "message": "payment database pool wait returned to normal", "active_connections": 24, "max_connections": 50, "pool_wait_ms": 38, "duration_ms": 112},
            {"level": "info", "event": "checkout.completed", "message": "GET /api/checkout completed", "route": "/api/checkout", "status": 200, "duration_ms": 91, "db_query_ms": 41},
        ],
    ),
    (
        "inventory-api",
        [
            {"level": "info", "event": "deployment.completed", "message": "deployment completed", "version": "2026.12.07-rc2", "replicas": 3, "duration_ms": 76},
            {"level": "info", "event": "inventory.read", "message": "GET /api/inventory completed", "route": "/api/inventory", "status": 200, "duration_ms": 68, "cache": "hit"},
            {"level": "warn", "event": "inventory.cache.miss", "message": "inventory cache miss rate is elevated", "cache_miss_rate": 0.42, "duration_ms": 820, "cache": "redis"},
            {"level": "error", "event": "inventory.cache.timeout", "message": "redis read timed out; falling back to database", "cache": "redis", "duration_ms": 2100, "timeout_ms": 2000},
            {"level": "warn", "event": "inventory.latency_high", "message": "inventory endpoint exceeded latency objective", "route": "/api/inventory", "p95_ms": 1860, "threshold_ms": 500, "duration_ms": 1860},
            {"level": "error", "event": "inventory.read.failed", "message": "inventory database fallback exceeded request deadline", "route": "/api/inventory", "status": 504, "duration_ms": 3000, "dependency": "inventory-db"},
            {"level": "info", "event": "inventory.cache.recovered", "message": "redis response time returned to normal", "cache": "redis", "duration_ms": 24, "cache_miss_rate": 0.03},
            {"level": "info", "event": "inventory.read", "message": "GET /api/inventory completed", "route": "/api/inventory", "status": 200, "duration_ms": 73, "cache": "hit"},
        ],
    ),
    (
        "identity-api",
        [
            {"level": "info", "event": "deployment.completed", "message": "deployment completed", "version": "2026.12.07-rc2", "replicas": 2, "duration_ms": 61},
            {"level": "info", "event": "token.issued", "message": "access token issued", "route": "/oauth/token", "status": 200, "duration_ms": 92, "dependency": "identity-db"},
            {"level": "warn", "event": "identity_db.pool_wait", "message": "identity database pool wait increased", "active_connections": 18, "max_connections": 20, "pool_wait_ms": 620, "duration_ms": 711},
            {"level": "error", "event": "identity_db.acquire_timeout", "message": "identity database connection acquisition timed out", "active_connections": 20, "max_connections": 20, "pool_wait_ms": 2500, "duration_ms": 2500},
            {"level": "error", "event": "token.issue.failed", "message": "token issuance failed while loading user session", "route": "/oauth/token", "status": 503, "duration_ms": 2508, "dependency": "identity-db"},
            {"level": "warn", "event": "identity.latency_high", "message": "token endpoint p95 exceeded latency objective", "route": "/oauth/token", "p95_ms": 1980, "threshold_ms": 400, "duration_ms": 1980},
            {"level": "info", "event": "identity_db.pool_recovered", "message": "identity database pool wait returned to normal", "active_connections": 8, "max_connections": 20, "pool_wait_ms": 31, "duration_ms": 105},
            {"level": "info", "event": "token.issued", "message": "access token issued", "route": "/oauth/token", "status": 200, "duration_ms": 88, "dependency": "identity-db"},
        ],
    ),
]


def push(service, event):
    timestamp = str(time.time_ns())
    event = copy.deepcopy(event)
    latency_factor = random.uniform(0.8, 1.25)
    for field in ("duration_ms", "pool_wait_ms", "db_query_ms", "p95_ms"):
        if field in event:
            event[field] = max(1, round(event[field] * latency_factor))
    if "active_connections" in event:
        event["active_connections"] = max(
            1, min(event["max_connections"], event["active_connections"] + random.randint(-2, 2))
        )
    if "cache_miss_rate" in event:
        event["cache_miss_rate"] = round(
            min(1, max(0, event["cache_miss_rate"] * random.uniform(0.75, 1.25))), 2
        )
    event["request_id"] = str(uuid.uuid4())
    line = json.dumps(event, separators=(",", ":"))
    payload = json.dumps(
        {
            "streams": [
                {
                    "stream": {"service_name": service, "environment": "demo"},
                    "values": [[timestamp, line]],
                }
            ]
        }
    ).encode()
    request = urllib.request.Request(
        "http://incident-lens-loki:3100/loki/api/v1/push",
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    urllib.request.urlopen(request, timeout=5).close()


log_interval = max(0.1, float(os.getenv("LOG_INTERVAL_SECONDS", "2")))
deployed_services = set()

while True:
    for service, events in scenarios:
        for event in events:
            if event["event"] == "deployment.completed" and service in deployed_services:
                continue
            try:
                push(service, event)
            except Exception as error:
                print(f"push failed for {service}: {error}", flush=True)
                time.sleep(2)
                continue
            print(f"{service} {event['level']}: {event['event']}", flush=True)
            if event["event"] == "deployment.completed":
                deployed_services.add(service)
            time.sleep(random.uniform(log_interval * 0.75, log_interval * 1.25))
