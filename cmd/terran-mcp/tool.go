package main

const fleetTool = `{
  "name": "fleet_status",
  "description": "Inspect Terran enrollment and configuration or check a local Linux Go project. By default only the execution host is visible: in an Amp orb this is the orb. Refresh may contact selected SSH peers for configuration summaries and update private observation history. It never changes managed files or runs tasks.",
  "inputSchema": {
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "device_ids": {
        "description": "Use IDs from the visible roster. Omit for all visible devices; [] selects none.",
        "type": "array", "uniqueItems": true, "maxItems": 128,
        "items": {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"}
      },
      "refresh": {
        "description": "Request current checks. Without a refresh, only inventory and history are available and readiness is unknown.",
        "type": "boolean", "default": false
      },
      "task": {
        "description": "Request a recommendation for a configured project and exact commit. A commit does not include uncommitted changes.",
        "type": "object", "additionalProperties": false,
        "required": ["activity", "project_id", "revision"],
        "properties": {
          "activity": {"type": "string", "const": "go.test.linux"},
          "project_id": {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$"},
          "revision": {"type": "string", "pattern": "^([0-9a-f]{40}|[0-9a-f]{64})$"}
        }
      },
      "requirements": {
        "description": "Check the execution OS without selecting an executor. With go.test.linux, omit requirements or specify linux only.",
        "type": "array", "maxItems": 1,
        "items": {
          "type": "object", "additionalProperties": false,
          "required": ["capability", "equals"],
          "properties": {
            "capability": {"type": "string", "const": "environment.os"},
            "equals": {"type": "string", "enum": ["linux", "darwin"]}
          }
        }
      }
    }
  }
}`
