# H2H rerolls: two-stage release and rollback

The bridge and activation use the same PostgreSQL schema and match state version. Both read and write reroll history, keep the shared per-seat revision across picks and rerolls, and preserve state through deadline settlement. The bridge omits `draft.rerolls_used` and `draft.franchise_locked` and does not register the reroll route. The client hides rerolls without that metadata. During bridge rollback all reroll POSTs (including exact retries) return 404; picks and settlement remain available. When activation is restored, an exact retry of a still-active match’s committed action returns the current view without applying it again.

| Phase | Deploy | Safe rollback |
| --- | --- | --- |
| 1 | Bridge (reroll capability off). Verify real authenticated picks; verify metadata is absent and POST returns 404. Record the exact known-good bridge artifact. | Pre-bridge is safe **only** if no reroll-bearing records have ever been exposed to it and activation has not written any. If activation did not run at all, that condition is met. |
| 2 | Activation (the single release-constant flip). Proceed only after bridge deployment and verification, and after ensuring no pre-bridge workers/instances can write matches. Smoke-test reroll, pick and settlement. | **Bridge only.** Move all serving instances and settlement workers to that exact bridge. Do not restore/discard committed match state or change schema. If a stale page offers a reroll, refresh the match to hide the controls and continue drafting. |

**After activation, never roll back to a pre-bridge writer against a database containing reroll-bearing records.** Old binaries can load the record but can reuse a revision or drop command history when they write it. A healthy read or readiness check is not an adequate rollback test. Roll forward from the bridge with the same activation artifact or a compatible successor.

## Local rehearsal

Use three native builds from immutable snapshots (pre-bridge, bridge and activation) and run from the activation checkout. Use Python 3, Node, and PostgreSQL CLI tools on `PATH`:

```sh
python3 -u release/verify-h2h-reroll-rollback.py \
  /path/to/pre-bridge /path/to/bridge /path/to/activation release/catalog.json.gz
```

The harness creates and tears down its own local database cluster, uses the pinned catalog and context shipped in `release/`, makes real picks across each binary transition, forces deadline settlement while the bridge is running, and exercises the Node client against activation on a fresh database. Never point release verification at production. The local binaries and rehearsal are not evidence that the bridge has been deployed anywhere.
