---
schema: incident-record/1
id: 2026-01-07-test-b-read-the-host-home-config
title: "TestConfigB read a config file under the host HOME"
level: record
status: open
selfheal: ""
fingerprint: "host-state-test:home-config"
signals: ["cycle:204:3", "cycle:204:9"]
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

# TestConfigB read a config file under the host HOME

## Summary

The test failed on this host only, and CI stayed green. The test passed with a temporary `HOME` and failed with the host `HOME`.
