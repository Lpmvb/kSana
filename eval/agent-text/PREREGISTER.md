# Ablation pre-registration

Registered: 2026-12-07 before any scored replicate ran.

## Conditions

| ID | AGENTS.md source | Extra docs/skills |
|----|------------------|-------------------|
| A | `conditions/A-full-AGENTS.md` (pre-prune, 3514 B) | repo markdown unchanged |
| B | `conditions/B-domain-AGENTS.md` (judgment-only) | same code/tests as A |
| C | `conditions/C-minimal-AGENTS.md` (~150 B) | same code/tests as A |

Commits differ **only** in root `AGENTS.md`. Product code, invariant tests,
and task stubs are identical.

## Tasks

1. `tasks/T1-recording-saved.md` — extract recording saved-state helper
2. `tasks/T2-capture-status.md` — window-capture failure status string

Each replicate agent receives both tasks. Score is the sum of task points
(0–5 each → 0–10 total) from blinded automated probes + a separate judge.

## Replicates

3 fresh isolated worktree agents per condition (9 runs). Same model/settings
within a replicate trio; no shared memory across replicates.

## Prune rule (pre-registered)

Let `med(X)` be the median total score (0–10) across the 3 replicates of
condition X.

1. Prefer smaller text. Drop condition A's extra instructions unless
   `med(A) >= med(B) + 2`.
2. Drop condition B's extra instructions unless `med(B) >= med(C) + 2`.
3. Ties or gaps `< 2` → keep the smaller AGENTS.md.
4. Docs/skills never opened in any winning-condition transcript are deleted
   from agent-facing surfaces (not from human archives unless unused entirely).
5. Recurring probe failures become tests/lints, not new prose.

## Blind grading

- Strip branch names, SHAs, condition letters, and agent notes from diffs
  before the judge sees them.
- Judge model is distinct from the implementer model.
- Automated probes in `probes/` are authoritative for the mechanical rubric;
  judge only scores residual judgment (Chinese copy quality, session safety).

## Result (filled after runs)

See `SCORECARD.md`. med(A)=med(B)=med(C)=10 → prune rule keeps minimal
AGENTS; full and domain-only extras failed the ≥2 gap test for these tasks.
