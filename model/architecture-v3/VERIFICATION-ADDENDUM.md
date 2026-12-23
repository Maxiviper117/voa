# Voa core: official TLA-ts workflow recheck
23 December 2026. Supersedes verification counts in the earlier architecture plan. First-class typed programs and signal projections remain the decision. No product Go code has been implemented or formally checked here.

## Method
Read https://www.tla-ts.com/llms.txt, the official skill at https://raw.githubusercontent.com/aidenybai/tla-ts/main/skills/tla/SKILL.md, and its checking-TLA, temporal-properties, limits, reading-a-failure and CLI guides. Direct TLA+ modules are appropriate for modeling a future Go architecture. Installed the documented npm package tla at 0.0.24 in a disposable project. Earlier runs used tla-ts 0.0.22. Run: tla Model.tla -config Model.cfg -noTE. Verify checker exit status, completed search and expected property error text; parse errors/unsupported operations are not successes. Baseline logs show full graph completion and zero states remaining. Deadlock checking disabled for finite terminal states, while Progress explicitly verifies enabled work and temporal progress. No fairness is assumed of human input, external I/O or an indefinitely blocked app actor.

| Model | Baseline states | Injected variants caught |
|---|---:|---:|
| Requests | 66,092 | 5 |
| Publish | 160 | 3 |
| Scope | 2,596 | 3 |
| Effects | 356 | 2 |
| Features | 4,902 | 4 |
| Ingress | 39 | 3 |
| Progress | 40 | 2 |
| SaveOutcome | 104 | 3 |
| **Total** | **74,289** | **25** |

Previous six baselines and 20 mutants rerun on 0.0.24 with matching results. Progress models two waiting worker completions, one completion slot, one input slot, continuous possible input refill, explicit turn-based arbitration, and explicit shutdown retirement. CompletionProgress and InputProgress pass under conditional weak fairness of admission and dispatch: continuously enabled scheduler actions eventually execute. Not a proof about Go scheduling or a blocked reducer. Implement finite per-turn budgets and test shutdown. Ordinary priority scheduling can starve a queued terminal result.

SaveOutcome models one logical persistence operation and at most two overlapping attempts; service atomically deduplicates by stable logical ID; application and replies are asynchronous; timeouts, cancellation and reconciliation are included. Old submitted requests may still apply after cancellation while a retry is in flight. This assumes an idempotent service; real service implementation must verify DB unique constraints/transactions, or reconcile without retry if the external provider lacks safe idempotency.

## New counterexamples
1. Input-priority starvation (Progress-1, exit 13). Repeated input refill and processing returns to same queued completion state; dispatcher still runs but result never delivered. Alternate ready lanes or bound the service quota.
2. Scheduler stalls (Progress-2, exit 13). Admit and deliver one worker; admit second worker; receive/process/refill input, then stutter indefinitely. Both progress properties fail without scheduling assumptions. Keep admission and dispatch running while live; explicit retirement on shutdown.
3. Double durable write (SaveOutcome-1, exit 12). Start -> apply first attempt -> timeout -> retry -> apply second attempt. Deduplicate across attempts by stable logical operation ID. UI request/generation IDs are separate.
4. Premature success (SaveOutcome-2, exit 12). Start -> mark saved before server applies. Stay Saving until positive acknowledgement/reconciliation.
5. False failure after cancel (SaveOutcome-3, exit 12). Start -> cancel while submitted and uncertain -> mark Failed. Cancellation does not retract a remote write; preserve Unknown until reconciled.

Full numbered traces and exit codes for all 25 mutants, and all eight passing baselines, are included in verification-logs. These are intentionally planted broken model variants, not confirmed defects in current Voa code. The model-based acceptance tests are for the planned implementation.

## Implementation gates
- Explicit round-robin or weighted bounded admission instead of relying on raw channel select for fairness. Test saturated lanes, worker shutdown, and app responsiveness with gated fake services and Go race tests.
- Distinguish persistence operation ID from UI request token. Test actual idempotency and lost acknowledgement using a real transactional fake DB/service.
- Cross-check Go traces with model steps and native end-to-end tests; no state count replaces implementation testing. These eight independent finite models are not a composed state space or general proof of full application correctness.

Re-run: npm install --no-save tla@0.0.24; LOG_DIR=verification-logs TLA=/absolute/path/node_modules/.bin/tla bash verify.sh
