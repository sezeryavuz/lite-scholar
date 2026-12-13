# Security policy

**Confidential reporting is not configured.** On 2026-12-13 the repository
reported private vulnerability reporting disabled. There is no verified
alternative address. Do not post vulnerabilities, private inputs, full logs or
reproductions in public issues, discussions or pull requests. Hold sensitive
details locally. A repository administrator must enable and test a confidential
path before inviting reports. This file confers no access.

Once a path is verified, use it to share the affected commit, platform,
impact, minimum synthetic example and mitigations. Proposed maintainer targets
are acknowledgment within three working days, an initial severity and scope
assessment within seven and weekly private updates until coordinated resolution.
There are no supported releases yet. A future release must state its security
window and recovery path.

## Handling an incident

- Stop exposure and pause the affected operation. Preserve lawful evidence
  privately and review derived data, caches, client grants and earlier exports.
- For suspected access loss, end the session, isolate the installation,
  revoke affected credentials with their issuers and rotate access separately.
  Assume a self-hosted operator can inspect files, process memory and traffic.
- Quarantine a parser or provider on unexpected behavior. Never weaken the
  helper sandbox to accept a file. Check other editions for changed warnings.
- Reproduce with original synthetic inputs in an isolated checkout. Review
  patches and recovery evidence independently. Do not send a paper or a key
  to a debugger or upload a crash report.
- Restore a matched, verified binary and data copy with later withdrawals
  applied. Keep external access off until quota history, consent, exposure and
  access controls have been rechecked.

See [GitHub's reporting setup](https://docs.github.com/en/code-security/security-advisories/working-with-repository-security-advisories/configuring-private-vulnerability-reporting-for-a-repository)
for the administrative decision.
