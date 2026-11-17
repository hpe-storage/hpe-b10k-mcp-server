---
name: cpg-growth-analysis
description: >
  Estimate when a CPG growth warning alert will fire on an HPE Alletra Storage
  array, or determine why one already fired. Use this skill when a user asks
  how long until a CPG fills up, when the growth warning will trigger, or wants
  to understand recent CPG growth behavior.
---

# CPG Growth Warning Analysis

Use this skill when the user asks something like:

> "How long until the growth warning fires for CPG X?"
> "Why did I get a CPG growth alert?"
> "At the current write rate, when will cpg1 hit the warning threshold?"

Your job is to collect current CPG state and recent growth-rate data, apply
the correct field relationships, and produce a time-to-alert estimate with
appropriate caveats — or explain why the alert already fired.

---

## Critical Field Relationships

These are non-obvious. Get them wrong and your estimate will be off.

| Question | Correct field | Common wrong field |
|----------|---------------|--------------------|
| What triggers the warning? | `totalSizeMiB` ≥ `sdGrow.warnMiB` | ~~`freeSizeMiB`~~ or ~~`usedSizeMiB`~~ |
| What is the warning threshold? | `sdGrow.warnMiB` | ~~`warnPercent`~~ (separate mechanism) |
| Has the warning fired? | `alert.warn` ≠ `"--"` | ~~`state.overall`~~ |
| What does SR `Total_Space_MB` map to? | `totalSizeMiB` | ~~`Used_MB`~~ |
| Free space inside existing LDs | `freeSizeMiB` | (not the disk pool) |
| Long-term growth headroom | `freeForAllocationMiB` | (total disk pool available) |
| Disk pool space (pre-claim by CPG) | `spaceCpg.usemb` | (not yet allocated to LDs) |

**Key insight:** The CPG does NOT grow continuously. It allocates space in
batches (LD chunks). When `freeSizeMiB` is large, `totalSizeMiB` is stable
even while data is being written. The CPG allocates another LD batch only when
`freeSizeMiB` nears zero. Your ETA estimate must account for this.

---

## Prerequisites

1. **Connect to the array** with `hpe-alletra-connect` if not already connected.
2. **Confirm CPG name** from the user. If not provided, list CPGs with
   `hpe-alletra-list-cpgs` and ask.

---

## Step 1 — Get Current CPG State

```
hpe-alletra-list-cpgs array=<array>
```

From the result for the target CPG, extract:

| Field | Purpose |
|-------|---------|
| `sdGrow.warnMiB` | Warn threshold |
| `sdGrow.limitMiB` | Hard limit (0 = unlimited) |
| `sdGrow.sizeMiB` | Nominal LD size per auto-grow event |
| `totalSizeMiB` | Current total allocated SD space — **the key metric** |
| `freeSizeMiB` | Free space within current LD allocation |
| `freeForAllocationMiB` | Disk pool space available for future CPG growth |
| `alert.warn` | `"--"` if no active alert, timestamp string if alert fired |
| `alert.limit` | `"--"` if no limit alert |
| `state.overall` | Overall CPG health |

**If `alert.warn` ≠ `"--"`, the warning has already fired.** Report that
and the timestamp, then check `hpe-alletra-list-alerts` to confirm the
active alert message.

**Compute the gap:**
```
gap_MiB = sdGrow.warnMiB - totalSizeMiB
```
If `gap_MiB ≤ 0`, the threshold is already exceeded (alert should be active).

---

## Step 2 — Get Recent Growth Rate from System Reporter

Fetch high-resolution (5-minute interval) cpgspace statistics:

```
hpe-alletra-get-performance-stats-cpgspace array=<array> cpgName=<cpg> resolution=HI
```

This returns a time-series of records. The key field is **`Total_Space_MB`**
(maps to `totalSizeMiB`). **Do not use `Used_MB`** — that tracks data written
within the current allocation, not the allocation growth that triggers the alert.

### Computing the growth rate

1. Take the most recent N records (cover at least 30–60 minutes for stability).
2. Compute:
   ```
   rate_MiB_per_hr = (Total_Space_MB[latest] - Total_Space_MB[N intervals ago])
                     / (N * 5 / 60)
   ```
3. Check for large step-changes in the series. The CPG allocates in batches
   (typically a multiple of `sdGrow.sizeMiB`). A sudden jump followed by a
   flat period means a growth event happened — the CPG is now stable until
   its current free space is consumed.

### Checking if growth has stalled

If `Total_Space_MB` has been flat for the last several intervals, the CPG has
not allocated new LDs recently. In this case:

- **Rate of `totalSizeMiB`** = 0 (temporarily)
- **Actual write rate** is visible in `Used_MB` — data is being written into
  the existing free space (`freeSizeMiB`)
- The CPG will allocate the next LD batch once `freeSizeMiB` is nearly exhausted

Estimate time until next LD allocation:
```
time_to_next_grow_hr = freeSizeMiB / write_rate_MiB_per_hr
```

Where `write_rate_MiB_per_hr` is derived from `Used_MB` changes in HI stats.

---

## Step 3 — Estimate Time to Alert

### Simple case (growth is steady and frequent)

If `totalSizeMiB` has been growing continuously in recent HI stats:
```
eta_hr = gap_MiB / rate_MiB_per_hr
```

### Realistic case (growth is bursty with flat periods)

The CPG allocates in chunks. Model it as:

1. **Time until next LD allocation** = `freeSizeMiB / write_rate_MiB_per_hr`
2. **Each allocation adds** ≈ `N × sdGrow.sizeMiB` MiB to `totalSizeMiB`
   (N is typically 2–3 in practice; the array decides based on load)
3. **Count how many more allocations** are needed to cross `sdGrow.warnMiB`
4. **Sum their estimated timings** to get the final ETA

Present the estimate as a range, not a point-in-time, given the uncertainty
in write rate and chunk sizing.

---

## Step 4 — Check Alert Status and History

```
hpe-alletra-list-alerts array=<array>
```

Look for alerts with message text containing the CPG name and "warning" or
"allocation warning". The alert record includes:

- `originEvent.message.default` — human-readable alert message
- `originEvent.severity` — INFO / WARNING / etc.
- Timestamp of when the alert was posted

If the threshold was recently raised by the user (clearing the alert), the new
gap needs to be recalculated from the current `totalSizeMiB` and new `warnMiB`.

---

## Step 5 — Present the Estimate

Structure your response as:

1. **Current state** — `totalSizeMiB` vs `sdGrow.warnMiB`, gap in MiB
2. **Write rate** — observed rate over what window; note if rate changed recently
3. **Free space buffer** — how much `freeSizeMiB` the CPG has before it needs
   to allocate again, and how long that buys at current write rate
4. **ETA** — estimated time to alert, as a time-of-day (with timezone!) or
   "N hours from now"; give a range if write rate is variable
5. **Caveats** — note if write rate is trending up/down, if the CPG has plenty
   of `freeForAllocationMiB`, or if the threshold was recently changed

**Always include timezone in time-of-day estimates.**

---

## Step 6 — Re-check on Request

If the user asks to re-verify an earlier estimate:

1. Reconnect if the session has expired (`hpe-alletra-connect`)
2. Re-fetch CPG state and HI stats
3. Compare new `totalSizeMiB` to what it was before
4. Recompute write rate using the fresh window
5. Note whether the rate has increased, decreased, or held steady vs. the
   prior estimate — and revise the ETA accordingly

---

## Common Pitfalls

| Pitfall | What to do instead |
|---------|--------------------|
| Using `Used_MB` from SR to track `warnMiB` progress | Use `Total_Space_MB` — that's what the alert compares |
| Treating `freeSizeMiB` as headroom to the warn threshold | It's headroom to the *next LD allocation*, not the warn |
| Assuming the growth rate from `Total_Space_MB` is constant | Check for flat periods — CPG is bursty, not continuous |
| Forgetting that sessions expire (~2 hours idle) | Re-connect with `hpe-alletra-connect` before re-checking |
| Giving a single point-in-time ETA | Give a range; write rates fluctuate significantly |
| Ignoring `freeForAllocationMiB` | If it's large, the CPG has runway far beyond the warn — important context |

---

## Example API Sequence

```
# 1. Check CPG thresholds and current state
hpe-alletra-list-cpgs array=discovery

# 2. Confirm whether alert already fired
hpe-alletra-list-alerts array=discovery

# 3. Get recent growth rate (HI = 5-min intervals)
hpe-alletra-get-performance-stats-cpgspace array=discovery cpgName=cpg1 resolution=HI

# 4. Get hourly view for longer trend
hpe-alletra-get-performance-stats-cpgspace array=discovery cpgName=cpg1 resolution=HOURLY
```

When computing the rate, use a 30–60 minute window for stability. Use the
hourly resolution for longer-term trend confirmation.
