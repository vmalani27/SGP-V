# Architecture & Tools — LabOps

LabOps is a local-first learning framework for DevOps tools such as Linux and Docker. It provides a terminal experience and sandboxed containers on the student's machine. Course content can be synced from a CDN and used offline afterward.

## Philosophy

- **Local-first:** Student data and progress stay on the student's machine. Course content is stored locally after it is synced.
- **Container runtime:** Lab and demo containers require Sysbox on native Linux or inside the selected WSL2 distro on Windows. The CLI refuses to start them without it.
- **Zero‑cloud operation:** The platform can operate offline after the initial content sync; it does not depend on continuous cloud spend.
- **Extensible roadmap:** When the foundation is solid, the project can produce full‑course roadmaps covering a wide range of DevOps topics, all authored locally and distributed via static CDN bundles.

## Current Stack

- Go daemon (`labops`) – single binary, embeds static Next.js UI, serves HTTP/WS APIs.
- Next.js UI – statically exported and embedded in the Go daemon; course data is fetched at runtime from the local content API.
- Content sync – polls a CloudFront CDN for versioned tarballs (SHA256‑verified).
- Gitea container – local Git server for exercises on port 3001; repositories and its database persist in `~/.labops/git-data`.
- Container runtime – Sysbox (user‑namespace isolation) on Linux/WSL2.
