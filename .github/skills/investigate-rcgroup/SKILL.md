---
name: investigate-rcgroup
description: >
  Investigate Remote Copy group issues on HPE Alletra Storage arrays.
  Use this skill when a user reports an RC/replication problem and wants
  to understand what happened during a specific time window.
---

# Investigate Remote Copy Group Issues

Use this skill when the user reports a Remote Copy (RC) issue and wants a
root-cause analysis for a specific RC group and time window. The user will
typically say something like:

> "I had an issue with RC group XXX yesterday between 8am and 12pm, tell me what happened"

Your job is to gather evidence from the array, correlate it, and present a
clear timeline of what went wrong, who/what caused it, and what the impact was.

---

## Prerequisites

1. **Connect to the array** using the `hpe-alletra-connect` tool if not already connected.
2. **Identify the inputs** from the user's request:
   - **Array name/alias** (source array)
   - **RC group name** (e.g., "vvset")
   - **Time window** — convert to minutes-ago for `min-minutes` or to Unix epoch
     seconds for `start-time`/`end-time` filters.

If the user doesn't specify an array or RC group name, ask them.

---

## Step 1 — Get the Current RC Configuration (Baseline)

Gather the full RC topology so you can compare against the degraded state:

1. `hpe-alletra-list-remotecopygroups` — group state, mode (sync/async), policies, target status
2. `hpe-alletra-list-remotecopytargets` — target health, type (FC/IP), quorum config
3. `hpe-alletra-list-remotecopylinks` — link states, port positions, throughput
4. `hpe-alletra-list-remotecopygrouptargets` — per-target policies (auto_recover, auto_failover, etc.)
5. `hpe-alletra-list-remotecopygroupvolumes` — volume membership

Present a brief summary of the current state. Note anything currently degraded.

---

## Step 2 — Search Event Log for RC and Port Events

Use `hpe-alletra-list-eventlog` with time filters to find what happened:

### 2a. RC-related events
```
hpe-alletra-list-eventlog array=<array> component=rcopy min-minutes=<N>
```
Or with `start-time`/`end-time` for a specific window.

Look for:
- RC group state changes (started → stopped, sync → async failover)
- RC link failures
- RC target connectivity loss

### 2b. Port events (RC uses FC or iSCSI ports)
```
hpe-alletra-list-eventlog array=<array> component=PORT min-minutes=<N>
```

Look for:
- "Target Mode Port Went Offline" — indicates cable pull or switch-side disable
- "Port X:Y:Z Degraded" — link down
- "Port X:Y:Z Normal (Online)" — recovery

### 2c. Broader event search
If the RC group name is known, also search:
```
hpe-alletra-list-eventlog array=<array> component=<rcgroup_name> min-minutes=<N>
```

**Key pattern recognition:**
- If only specific RC ports went offline with no audit trail → likely switch-side
  or cable event
- If ALL ports on a slot went down simultaneously → switch port disable or fabric issue
- If ports went offline AND there's an audit entry → array-side admin action

---

## Step 3 — Search Audit Log for Admin Actions

```
hpe-alletra-list-auditlog array=<array> min-minutes=<N>
```

Also filter specifically:
```
hpe-alletra-list-auditlog array=<array> min-minutes=<N> op-name=port
hpe-alletra-list-auditlog array=<array> min-minutes=<N> object-name=<rcgroup_name>
```

Look for:
- `controlport offline` — someone disabled a port
- `controlport rst` or `controlport online` — someone re-enabled a port
- `stoprcopygroup` — someone stopped replication
- `setrcopygroup` — policy changes
- `dismissrcopyvv` / `admitrcopyvv` — volume membership changes

**Record who did it:** username, role, source IP address, timestamp.

---

## Step 4 — Check for UI Tasks

If the action was done via the array's onboard UI (SSMC/management console),
there will be a task record:

```
hpe-alletra-list-tasks array=<array>
```

Search through tasks for:
- `name` = "Disable port" / "DISABLE_PORT"
- `name` = "Edit FC port" / "EDIT_FC_PORT"
- Commands containing `controlport offline` or the port position (e.g., `1:3:3`)
- Tasks with `type` = "UI Task"

The task's `aggregateToken` will match the audit log entry, tying the UI action
to the CLI command it executed.

---

## Step 5 — Check Performance Impact

Use port performance statistics to quantify the I/O impact:

```
hpe-alletra-get-performance-stats-ports array=<array> ports=["<port1>", "<port2>"]
```

Where port1/port2 are the RC link port positions (from Step 1).

**What to look for:**
- IOPS dropping (e.g., from 60 to 30 = lost one of two paths)
- IOPS dropping to 0 = total loss of RC traffic
- Busy% and queue length changes
- Service time spikes indicating congestion

**Timeline analysis:**
- Compare "before" metrics (steady state) to "during" (degraded) to "after" (recovery)
- Stats are at 5-minute resolution (HI mode), so brief outages (<5 min) may fall
  between samples

---

## Step 6 — Check Alerts

```
hpe-alletra-list-alerts array=<array>
```

Filter for alerts related to:
- `remote_copy_targets` — "All remote copy links to a target are down"
- `ports` with the affected port positions — "The specified port went offline"
- Any severity=Degraded or severity=Critical alerts in the time window

---

## Step 7 — Synthesize and Present Findings

Present your findings as a clear incident report:

### Report Structure

1. **Summary** — One sentence: what happened, when, duration, current state
2. **Timeline** — Chronological sequence of events with timestamps (include timezone!)
3. **Root Cause** — What triggered the issue:
   - Admin action (who, from where, what command)
   - Switch/fabric event (no audit trail, but ports went offline)
   - Unknown (if no evidence found)
4. **Impact** — Quantify:
   - Which RC links were affected
   - Whether the RC group stopped or stayed running (degraded)
   - Performance impact (IOPS/throughput loss, duration)
   - Whether data was at risk (total link loss vs. partial)
5. **Recovery** — How/when it recovered:
   - Auto-recovery (policy kicked in)
   - Manual intervention (who re-enabled what)
6. **Recommendations** — Based on findings:
   - If no auto-failover configured, suggest enabling it
   - If shared admin account used, suggest named accounts
   - If no quorum witness, note the gap for peer persistence

---

## Key Forensic Patterns

| Observation | Likely Cause |
|-------------|--------------|
| Port offline + `controlport offline` in audit log | Admin disabled port from array |
| Port offline + "Disable port" UI task | Admin disabled port from management UI |
| Port offline + NO audit trail + NO task | Switch-side disable, cable pull, or fabric issue |
| ALL ports on a slot down simultaneously | Entire switch or switch port group disabled |
| Only RC ports down, host ports fine | Targeted action on RC-specific ports |
| Rapid login/logout flurry from `mgmt_console` | Array's internal management polling during state change |
| `auto_recover` in group options + links restored | Automatic recovery after transient failure |

---

## Notes

- Always display timestamps with timezone (use the `.tz` field from API responses)
- The `lastModifiedEpoch` on RC links and groups tells you when they last changed state
- RC link version numbers increment on state changes — higher version = more changes
- Event log `severity` of "Degraded" means the array considers it a problem
- Audit log captures array-side actions only; switch/fabric actions leave no audit trail
  on the array but DO leave event log entries (port state changes)
- Performance stats use 5-minute intervals at HI resolution — short outages may not
  appear clearly in the data but will show in event log timestamps
