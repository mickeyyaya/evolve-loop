---
schema: incident-record/1
id: 2026-01-06-test-a-read-the-host-go-build-cache
title: "TestFloorA read the host go build cache"
level: record
status: fixed
selfheal: ""
fingerprint: "host-state-test:go-build-cache"
signals: ["cycle:202:7"]
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# TestFloorA read the host go build cache

## Summary

The test failed on this host only, and CI stayed green. The test passed with a private `GOCACHE` and failed with the host cache.
