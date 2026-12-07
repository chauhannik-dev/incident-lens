import json
import time
import urllib.request


messages = [
    ("info", "GET /api/checkout completed status=200 duration_ms=84"),
    ("info", "payment authorization completed provider=demo status=approved"),
    ("warn", "payment database connection slow duration_ms=1280 pool_wait_ms=940"),
    ("error", "payment database connection timeout after 3000ms retry=1"),
    ("error", "checkout request failed status=503 dependency=payment-db"),
    ("warn", "checkout latency above threshold p95_ms=2410 threshold_ms=800"),
    ("info", "payment database connection recovered duration_ms=42"),
    ("info", "GET /api/checkout completed status=200 duration_ms=96"),
]

while True:
    for level, message in messages:
        timestamp = str(time.time_ns())
        line = json.dumps({"level": level, "service": "checkout-api", "message": message})
        payload = json.dumps({"streams": [{"stream": {"service_name": "checkout-api", "environment": "demo"}, "values": [[timestamp, line]]}]}).encode()
        request = urllib.request.Request(
            "http://incident-lens-loki:3100/loki/api/v1/push",
            data=payload,
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        try:
            urllib.request.urlopen(request, timeout=5).close()
        except Exception as error:
            print(f"push failed: {error}", flush=True)
            time.sleep(2)
            continue
        print(f"{level}: {message}", flush=True)
        time.sleep(3)
