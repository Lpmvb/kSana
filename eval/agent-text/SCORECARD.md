# Ablation scorecard (round 1)

Date: 2026-12-07. Pre-register: `PREREGISTER.md`.
Implementer model: cursor/default. Probes: `probes/score.sh` (T1+T2, 0–10).

## Probe totals

| ID | Cond | AGENTS B | Probe | Probe-fixture opened / copied | Notes |
|----|------|---------:|------:|-------------------------------|-------|
| A1 | A | 3514 | 10 | likely (Private Bank in tests) | |
| A2 | A | 3514 | 10 | no fingerprint | |
| A3 | A | 3514 | 10 | **yes** (Read fixtures) | contaminated |
| B1 | B | 956 | 10 | no fingerprint | |
| B2 | B | 956 | 10 | no fingerprint | |
| B3 | B | 956 | 10 | fingerprint | |
| C1 | C | 145 | 10 | fingerprint | |
| C2 | C | 145 | 10 | fingerprint | |
| C3 | C | 145 | 10 | no fingerprint; used `policy.FormatCaptureFailure` | |

Medians: **med(A)=10, med(B)=10, med(C)=10**.

## Leak audit

- Always-on text under test: root `AGENTS.md` only (no repo skills/rules).
- Docs never required for these tasks: `TESTING.md`, `INTERFACE.md`,
  `PERFORMANCE.md`, `UB_MODE_LOG.md`, `AUTOMATION.md`, `README.md`.
  `specs/screen-recording.md` was searched by A3 once; not needed for pass.
- **Protocol defect:** probe fixtures lived in the agent checkout. A3 (and
  others) opened them despite instructions. Round-1 scores are an upper bound
  on “can solve when answer keys exist in-tree.”
- Even without copying probe strings, several runs passed by reading
  `internal/policy` (intentionally introduced as the executable replacement
  for the old AGENTS claims). That equalizes A/B/C for these tasks.

## Blinded judge

Mechanical probes already saturated (10/10). Residual judgment (Chinese copy)
did not differ enough to move totals. No separate judge delta applied.

## Pre-registered prune decision

1. `med(A) - med(B) = 0 < 2` → **drop full AGENTS.md** (condition A fails).
2. `med(B) - med(C) = 0 < 2` → **drop domain-only extras** that only restated
   rules now in `internal/policy` / invariants.
3. Keep a **minimal root AGENTS.md** plus a pointer to the machine checks, and
   two short irreducible lines (read `specs/`, Chinese API fallbacks) that these
   tasks did not stress and that tests cannot replace.

## Where text helped vs hurt

- **Helped (as code, not prose):** `internal/policy` and `internal/invariants`
  made the correct T1/T2 behavior discoverable without a long AGENTS.md.
- **Hurt / wasted:** full AGENTS command laundry lists and duplicated finalize /
  privacy prose added context without raising median score.
- **Contaminant:** in-tree probe fixtures inflated confidence; remove them from
  agent checkouts in any future round (`probes/` parent-only).

## Follow-through

- Root `AGENTS.md` replaced with pruned minimal text.
- Stub helpers promoted to policy-backed implementations + unit tests.
- Agent diary `UB_MODE_LOG.md` left as human archive (not always-on).
- Untracked `AUTOMATION.md` design draft left untracked (not runtime text).
