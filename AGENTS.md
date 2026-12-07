# AI Rules

- Read documentation as UTF-8.
- Before VM, deployment or debugging work, read `doc/vm.md`. Restore snapshots only on user request.
- Use Python `paramiko` for VM SSH, uploads and remote commands; do not use PowerShell `ssh` or `scp`.
- Before deploying, record the commit and back up `/root/robot`. Deploy only under `/root`; verify the process, ports and logs.
- Keep generated files in `/root/config/{conf,templates,keys,pvf,state,logs,tmp}`. Back up the entire config directory, keep the newest three backups and start with a fresh directory. Never migrate individual files automatically.
- Restart preserves the existing config directory; it must not run the deployment reset flow.
- Use the bounded stdout sink specified in `doc/vm.md`.
- Follow the state-packet combat route in `doc/combat.md`. Keep abandoned experiments to a short conclusion; reuse established evidence.
- Keep changes within this repository. Platform interfaces are documented in `doc/windows.md`.
