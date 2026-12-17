import json, sys
svc = sys.argv[1]; lines = [l for l in sys.stdin.read().splitlines() if l.strip()]
bad = []; nofield = []; req = 0; req_nocorr = []
for i, l in enumerate(lines, 1):
    try: d = json.loads(l)
    except Exception as e: bad.append((i, l[:200])); continue
    miss = [k for k in ("time", "level", "service") if k not in d]
    if miss: nofield.append((i, miss, l[:200]))
    if d.get("msg") == "http request":
        req += 1
        if not d.get("correlation_id"): req_nocorr.append((i, l[:200]))
print(f"{svc}: lines={len(lines)} not_json={len(bad)} missing_time_level_service={len(nofield)} http_request_lines={req} http_request_without_correlation_id={len(req_nocorr)}")
for x in bad + nofield + req_nocorr: print("  ", x)
