# Security Policy

## Reporting a Vulnerability

**Please do not open public issues for security vulnerabilities.**

Instead, report vulnerabilities via email to **security@lazybytez.de**.

Include as much of the following as possible:

- Description of the vulnerability
- Steps to reproduce
- Potential impact
- Suggested fix (if any)

## Response Timeline

- **Acknowledgement:** within 48 hours
- **Initial assessment:** within 5 days
- **Fix or mitigation:** depends on severity

## Supported Versions

Only the latest release is supported with security updates.

## Running conba Safely

- Anyone who can write the config file controls conba. It names the restic binary to
  run, the repository to write to, and whether commands from container labels are
  executed. Keep the file owned by the user that runs conba and writable only by them.
- conba reads `-c <path>`, `$HOME/.config/conba/conba.yaml` or `/etc/conba/conba.yaml`.
  It does not read a config file from the working directory.
- Access to the Docker socket is equivalent to root access on the host. Consider a
  socket proxy that only allows what conba needs: the ping, version, container list
  and exec endpoints. Set its address as `runtime.docker.host`.

## Scope

Third-party dependencies are monitored but not directly maintained by us.
If you find a vulnerability in a dependency, please report it upstream and notify us as well.
