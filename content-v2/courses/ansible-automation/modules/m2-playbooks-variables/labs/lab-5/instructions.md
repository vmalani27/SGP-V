# LAB-5 — Multi-Play Service & Verification Flow

Work inside `~/lab-5` using `servera.lab.example.com` and `serverc.lab.example.com`.

## Objectives

- Play 1 (`become: true`): ensure `httpd` is installed, active, enabled, and serving `LabOps Multi-Play OK` on `servera.lab.example.com`.
- Play 2 (`become: false`): verify HTTP `200` against `http://servera.lab.example.com/` from `serverc.lab.example.com`.
- Confirm a second playbook run completes cleanly.
