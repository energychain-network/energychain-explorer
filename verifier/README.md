# verifier

Standalone Go worker that consumes `verification_queue` jobs and tries to match
the supplied Solidity source against on-chain runtime bytecode.

* **Native**: invokes `solc --standard-json` (the multi-file standard JSON form)
  and compares deployed bytecode (metadata hash stripped per
  [verification.md](https://docs.soliditylang.org/en/latest/metadata.html)).
* **Sourcify fallback**: when native verification fails and
  `VERIFIER_SOURCIFY_FALLBACK=true`, the job is forwarded to a Sourcify server.

The matcher itself is intentionally pluggable — see `cmd/verifier/main.go` for
the integration point. We provide the queueing, retry, and bookkeeping; drop in
your preferred matcher (Sourcify uses a constructor-arg-tolerant variant).

## Running

```bash
DATABASE_URL=postgres://… \
EVM_CHAIN_ID=262144 \
VERIFIER_SOURCIFY_FALLBACK=true \
go run ./cmd/verifier
```

## Submitting a job

```sql
INSERT INTO verification_queue (address, source, compiler, optimizer, runs)
VALUES (decode('AbCd…', 'hex'), $$ {"language":"Solidity", "sources":{...}} $$,
        '0.8.26', true, 200);
```

The Next.js frontend exposes a `/contract/:addr/verify` form (TODO) that posts
into this same table.
