# LAB-5 — Multi-Play Service & Least-Privilege Verification

Work inside `~/lab-5` targeting `serverc.lab.example.com` and `servera.lab.example.com`.

## Objectives

- Play 1 (`become: true` on `serverc.lab.example.com`): create user `lab5app`, directory `/srv/lab5` (owned by `lab5app`, mode `0755`), and `/srv/lab5/status.txt` containing `LAB5_READY`.
- Play 2 (`become: false` on `servera.lab.example.com`): confirm reachability and write `VERIFIED` to `/tmp/lab5-check.ok` owned by `student`.
- Ensure `serverb.lab.example.com` and `serverd.lab.example.com` remain untouched.
