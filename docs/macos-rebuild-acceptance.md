# Disposable Apple Silicon rebuild acceptance (#92)

This is a manual test, not evidence that a release exists or #92 is resolved.
Run only after separate authorization for a clean, disposable Apple Silicon Mac.
Do not use a personal profile, real credentials or valuable home contents.

Start the clock before preparing the fixture. Record every command, edit, prompt, wait and retry. Mark the first setup attempt and first usable new shell separately.

## Prerequisites and stop gates

- Record macOS version, native arm64 terminal, starting tool inventory and authorization scope.
- Require an actual released arm64 binary demonstrably supporting #98/#99; otherwise BLOCKED.
- Follow [README release checks](../README.md#apple-silicon-plan-with-a-separate-profile-no-go-required): exact tag/full commit, final served-byte checksum, expected publisher, signing/notarization and Gatekeeper trust.
- Do not use v1.0.0, the source wrapper, a local Go build or a preliminary pre-sign checksum.
- No Go prerequisite or Go tool in the fixture; verify absence outside a restricted PATH too.
- Stop on missing prerequisites, trust warnings, unsafe/credential-bearing paths or unapproved prompts; never bypass trust or elevate to force progress.
- Reserve fresh fixture paths; stop on unexpected existing entries rather than overwriting or unlinking them.
- Use the verified executable (absolute `bin`) and a separate trusted synthetic Git checkout with an initial commit and local test identity. Set `profile_repo` to its absolute path and `export MACHETE_REPO_DIR="$profile_repo"` for all test commands.
- The README smoke test runs in a subshell. Set `bin` and `profile_repo` in your test shell; the sample assignments do not persist.

## Prepare and record fixture changes (not Machete effects)

1. Prepare `profiles/acceptance/` in the fixture checkout. Put `Brewfile` and `mise.toml` there and all managed test files under its `dotfiles/`. Leave `profiles/base/` absent to avoid inherited overrides.
2. Include Mise and one test formula in the Brewfile, and specify one runtime/version in `mise.toml`. Record expected items/versions. Require at least one initially absent formula and runtime; otherwise installation is untested.
3. Include distinct files `.acceptance-existing`, `.acceptance-fresh` and `.acceptance-untrack`. Before apply, create a regular home `.acceptance-existing` with different known sentinel bytes/mode; the other two home paths must be absent. Record independent hashes, types, targets and modes.
4. Keep a separate synthetic `.acceptance-unmanaged` home file outside the profile; record its bytes/mode. It must remain untouched, not be counted as restored.
5. Omit editor extension lists, saved services and defaults scripts for the minimal run and record N/A. If separately authorized fixtures include them, review each effect and independently observe service/default state; file-presence messages are not proof of restoration.
6. Record profile checkout revision/diff, rollback-tag inventory (`"$bin" history`), and both home/repo `.machete/profile` selections (including absence). Keep expected fixture data separate from observed output.

## Apply, inspect independently, repeat

7. Complete the README plan smoke test, replacing both instances of `sample` with `acceptance`. Restore normal PATH for Brew/Mise checks. Run `"$bin" --profile acceptance plan`; expect exit 0 and the named intended changes. Verify no checkout, live state or active-profile mutation from this preview.
8. Setup can request Xcode tools and download and run the Homebrew installer if Brew is absent. Stop unless these effects are approved. With reviewed effects authorized, run `"$bin" --profile acceptance setup --yes`; record exit, output, prompts and timing. Exit 0 is required for completed setup.
9. A Command Line Tools request is incomplete: expect exit 1, no setup-complete claim, and no restored dotfiles. Pause for separately authorized macOS installation, record all manual steps, then retry the same binary/profile; never treat the request as success.
10. Independently inspect exact effective symlink targets and source bytes, not just filenames. Verify the known preexisting bytes/mode in the new timestamped backup; ensure the unmanaged sentinel is unchanged.
11. Use Brew's own inventory/checks and the runtime manager/runtime's own versions to verify every selected formula/tool/version. A successful installer message alone is insufficient; capture discrepancies by item.
12. Open a new terminal and demonstrate a usable shell with the expected Brew/Mise/runtime available on its normal PATH in the selected runtime project. Record manual PATH or shell activation work separately. Record first-usable-shell time, total elapsed time and all intervening manual actions.
13. Run `"$bin" --profile acceptance doctor` and `"$bin" --profile acceptance diff`; expect exit 0 and no managed drift. Independently verify the same files/tools again.
14. Reapply the identical setup; require exit 0, no extra dotfile backups/relinking, and subsequent doctor/diff exit 0. Record targets, bytes, modes and selected tool versions before/after. Compare link device/inode and backup listings, and check that installers did not run again.
15. “Zero changes” means managed Brew/Mise/dotfile convergence, not zero side effects: record snapshot tags/Git changes and active-profile selection on every attempt. Setup can repeat services/defaults independently of that comparison.

## Named drift and controlled failure/retry

16. Fixture edit: add synthetic profile dotfile `.acceptance-drift` with fixed bytes, leaving its home path absent. Do not edit through an existing managed symlink (that edits the profile itself).
17. Run plan, doctor and `"$bin" --profile acceptance diff .acceptance-drift`: plan exits 0; doctor/selected diff exit 2 and identify the missing named item. Previews must not repair it or change the active profile.
18. Reapply setup; expect exit 0, exact new symlink/bytes and doctor/diff exit 0. Record this as intentional reconciliation, not second-apply idempotence.
19. Fixture edit: add a profile file `.acceptance-blocker` and create a new empty home directory at that same path. Run setup; require exit 1 and an error naming that item, not “Setup complete.” Record any earlier effects/snapshots; failure is not atomic rollback.
20. Preserve evidence and move only that newly created empty fixture directory to a reserved holding location; delete nothing. Retry identical setup; require exit 0, correct managed link and clean doctor/diff. Unexpected contents or an unsafe path means STOP, not cleanup.

## Remove management without losing contents

21. Run `"$bin" --profile acceptance untrack .acceptance-untrack`; independently require a regular home file with identical bytes/mode and no selected profile copy. This file is now unmanaged, not proven restored by a clean comparison.
22. Preview `"$bin" --profile acceptance uninstall --dotfiles`; require no changes or active-profile mutation. Authorize only the listed synthetic teardown, then run `"$bin" --profile acceptance uninstall --dotfiles --apply`.
23. Independently verify original known preexisting bytes/mode restored from backup, profile source copies preserved, no-backup managed links removed, untracked and unmanaged sentinels unchanged. Preview again before repeating the approved teardown; it must preserve those files.
24. Do not expect doctor/diff to report clean after teardown: still-tracked files now absent/regular are drift. Uninstall does not remove Brew/Mise packages, reverse services/defaults, restore history or clear snapshot/profile state; record what remains. No manual destructive cleanup or rollback is part of this test.

## Evidence and verdict

Use synthetic path aliases; retain detailed logs privately, with no identities, credentials or private paths.
```text
Verdict: NOT RUN | PASS | FAIL | BLOCKED; reason:
OS/arch; authorization; profile revision + fixture diffs:
Release tag/full commit; binary SHA256; publisher/trust checks:
Timeline: start / setup / CLT pause / usable shell / end; every manual action:
Step / command or fixture edit / exit / named expected effect / independent observation:
Files: original, backup, targets, bytes/modes, untracked/unmanaged; Brew/Mise versions:
Snapshots/Git/profile/service/default changes; teardown residuals:
Redacted evidence references; untested or blocked scope:
```
PASS requires every applicable step with independent matching observations.
FAIL: wrong contents/version/target, lost user bytes, hidden/non-named failure, false success, or failed convergence/retry.
BLOCKED: unavailable suitable release/Mac/authorization/prerequisite/trust verification; do not infer acceptance from unit tests.
