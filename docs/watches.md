# Reviewed recurring searches

Watches are off by default. They share the same usage history, response
validation, permissions, job lifecycle and storage limits as a manual search.
The older `/subscriptions` scenarios remain synthetic. A watch has no access
to session credentials, documents, additional pages or paid traffic.

## Try one offline

Start a disposable instance using a built checkout.

```sh
bin/lite-scholar serve --example --data "$(mktemp -d)" --watches
```

In **Search sources**, preview the offline exercise. Expand **Review a
recurring search** and choose a frequency and maximum starts. Select
**Dry run**. Review the exact route, allowed fields, dates and lifetime
ceilings. Only **Authorize this schedule** saves it. Automatic mode requires
an explicit checkbox. Otherwise use **Run due search** for each due slot.
**Recurring searches** lists history and lets you pause, resume or revoke.

For an independently authorized public watch, also enable a reviewed source
using `--connect`. Use only one route with approved public terms. Review the
provider's disclosure and retention terms separately. Restart without
`--watches` to stop all execution. Previously approved watches remain stored,
including their public terms. Do not display them to unauthorized users.
The reduced private service does not start timers.

## API

With a recent [owner session](integration.md#pick-the-smallest-grant), send
`POST /v1/watches` using the following example body. Replace the first
occurrence and expiry with future RFC 3339 times within 30 days of creation.

```json
{
  "request": {
    "plan": {"mode":"practice","pages":1,"question":"q1"},
    "first":"2027-01-02T10:00:00Z",
    "expires":"2027-01-06T10:00:00Z",
    "hours":24,
    "attempts":3,
    "bytes":3145728,
    "automatic":false
  }
}
```

The preview makes no outbound request. Confirm the identical request by
adding the returned `digest` as `confirm` alongside `request` within five
minutes and before the first slot. Use a fresh idempotency key. A policy
change invalidates the confirmation. A confirmed watch has an ID and state.

- `GET /v1/watches` requires `monitor:read`. Read the switch, exact grant,
  next due time, job and run IDs, owner or client actions and charged units.
- For an operator-managed client, include `watch` with that ID when issuing
  the working grant. Add `monitor:run`, `monitor:read` and `discovery:run`
  to its required scopes. This delegates only the approved due plan. The
  client cannot substitute terms or advance its clock. For practice without
  an application, the operator may execute the same endpoint.
- `POST /v1/watches/{id}/run` with `{}` starts one due occurrence. The CLI
  and MCP tool is `run_watch` with `watch` and a fresh `key`. This can
  disclose the approved public terms immediately for a connected watch.
  Use `schedules` for inspection without starting a slot. Follow the
  job and inspect coverage. Cancellation cannot undo an outbound request.
- `POST /v1/watches/{id}/control` accepts an owner action of `pause`,
  `resume` or `revoke` such as `{"action":"pause"}`. Revocation is final.
  To rotate a delegate revoke its client ID and issue a new grant.
  Removing the client does not revoke an independently scheduled timer.

A library allows up to eight concurrent watches. Each has 6–168 hours between
starts, 1–28 reserved attempts and 1–28 MiB maximum. Each slot reserves one
attempt and 1 MiB against its lifetime ceilings. The installation ledger
meters actual work against its automatic and daily pools. Each claim is
committed before dispatch. Restart cannot make the same slot available.
Missed slots produce a time gap, without a catch-up burst. An interrupted
claim needs review. Restores retire earlier watch IDs. Always review the
underlying run for partial, capped, skipped or exhausted sources.
