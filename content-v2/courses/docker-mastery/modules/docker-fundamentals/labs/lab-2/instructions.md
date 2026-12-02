# Lab 2: Diagnosing a Container Failure

## Scenario

Two containers should be present on this host: `api-service` and `payment-api`. Only `api-service` appears among the active containers. `payment-api` stopped unexpectedly, and you need to establish why from the evidence left behind.

## Your Goal

- Include stopped containers when inspecting container state.
- Capture the final line emitted by `payment-api` in `~/crash-reason.txt`.
- Capture the numeric status reported for `payment-api` in `~/exit-code.txt`.
- Remove `payment-api` while leaving `api-service` running.
- Capture the value of `DB_HOST` from `api-service` in `~/db-host.txt`.

## Acceptance Criteria

| Requirement | Verification Check |
| :--- | :--- |
| Container visibility | The stopped `payment-api` container is included in the investigation. |
| Crash evidence | `~/crash-reason.txt` contains the final error emitted by `payment-api`. |
| Exit status | `~/exit-code.txt` contains the recorded numeric status as a plain number. |
| Cleanup | `payment-api` no longer exists and `api-service` remains running. |
| Configuration evidence | `~/db-host.txt` contains only the `DB_HOST` value from `api-service`. |
