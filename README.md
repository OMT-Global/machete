# machete

```
                       _          _
  _ __ ___   __ _  ___| |__   ___| |_ ___
 | '_ ` _ \ / _` |/ __| '_ \ / _ \ __/ _ \
 | | | | | | (_| | (__| | | |  __/ ||  __/
 |_| |_| |_|\__,_|\___|_| |_|\___|\__\___|
```

**Hack your way through a fresh Mac.** 🔪

`machete` is the swiss army knife for macOS setup and maintenance: snapshot
your current Mac into Git, restore it on a new machine in one command, and
keep everything in sync over time. No clicking through System Settings at
2am. No "I think I had a Homebrew formula for that." Just one binary, one
repo, one command.

> 💡 Built as a single statically-linked Go binary. No bash dependency
> spaghetti, no `curl | sudo bash` shenanigans.

## ⚠️ Command Safety

`machete` is intentionally high-impact: it can install packages, symlink
files into `$HOME`, apply macOS defaults, start Homebrew services, and
rewrite tracked snapshots from the current machine state. Read what each
command does before pointing it at a machine you care about.

- `./machete setup --yes` installs missing Homebrew packages and Mise tools, reconciles dotfile symlinks and applies saved services and macOS defaults. Existing home files are backed up with timestamped names before symlinks are created.
- `./machete sync` pulls the latest repo changes and re-runs setup for the active profile.
- `./machete snapshot` copies selected live machine state into this repository. Review `git diff` before committing so private paths, identities, or secrets do not become portable profile data.
- `./machete defaults` applies the shell commands in `defaults/macos-defaults.sh` to the current macOS user.
- `./machete schedule` installs a per-user `launchd` job that runs `sync` and `update` on a schedule.

`plan`, `doctor`, `diff` and `history` are read-only inspection commands.

## 🛠️ Install

### Apple Silicon: plan with a separate profile (no Go required)

Use only a release that includes the exact-tag arm64 binary and its matching
SHA-256 file described below. **v1.0.0 predates this procedure and lacks
`plan`.** From the [release page](https://github.com/OMT-Global/machete/releases),
choose a specific stable tag. Verify the full commit ID for that tag against
the publisher's release record. Download both files into a new empty directory
and open Terminal there. Replace the example values with the actual tag,
commit, and absolute path to your existing trusted private profile checkout.
Keep that checkout separate from Machete's public source.

```bash
(
  set -eu
  tag=vX.Y.Z
  commit=REPLACE_WITH_FULL_COMMIT_ID
  profile_repo="/absolute/path/to/private profile"
  name="machete-$tag-darwin-arm64"
  test "$(uname -m)" = arm64
  test -d "$profile_repo/profiles/sample"
  test "$(shasum -a 256 "$name")" = "$(cat "$name.sha256")"
  chmod u+x "$name"
  bin="$PWD/$name"
  cd "$(mktemp -d)"
  export PATH=/usr/bin:/bin:/usr/sbin:/sbin
  if command -v go >/dev/null; then exit 1; fi
  test "$("$bin" --version)" = "machete version $tag+$commit"
  MACHETE_REPO_DIR="$profile_repo" "$bin" plan --profile sample
)
```

Use a native Apple Silicon terminal and a profile named `sample` (or replace
both occurrences). Use macOS system utilities for this check. Stop on any
failure or macOS trust warning; do not bypass Gatekeeper. The checksum detects
corruption, not an untrusted publisher. The restricted PATH can make installed
tools appear missing. Confirm the plan names the chosen profile and expected
changes, and check that neither the checkout nor the active profile changed.
Record the OS version, architecture, prompts, and result. Do not run setup
as part of this test.

For an additional manual smoke check on Linux or macOS, use an already trusted,
executable binary at an absolute path (not the source-tree wrapper):

```bash
bash scripts/ci/test-standalone-plan.sh /absolute/path/to/machete-vX.Y.Z-darwin-arm64 vX.Y.Z REPLACE_WITH_FULL_LOWERCASE_COMMIT
```

This builds and downloads nothing, invokes only `--version` and `plan`, and
checks synthetic profiles from an unrelated temporary directory with an
isolated HOME and no Go on PATH. It does not replace independent checksum and
publisher/trust verification, native staging, or the public Apple Silicon
walkthrough above; stop on any failure or trust warning.

Maintainers: from a pristine primary checkout (not a linked worktree) of
the exact stable tag, with Git, Go
and `shasum` installed, run `bash scripts/ci/package-darwin-arm64.sh vX.Y.Z`.
Keep caches and temporary files outside the checkout. The script checks Go's
embedded revision and clean status and produces two files in `dist/`.
It does not publish. The `.pre-sign.sha256` file checks only the build
output. **Never upload it as the release checksum.**

On an authorized Mac, verify the preliminary checksum before signing. Use
the approved Developer ID Application identity, hardened runtime and secure
timestamp. Submit the signed executable in a ZIP for Apple notarization and
require an accepted result. Verify the final executable's signature, expected
publisher and Gatekeeper assessment. Stop if signing, notarization or trust
checks are unavailable or fail. Only then, in the final artifact directory,
generate the public checksum over the exact bytes that will be served:

```bash
name="machete-$tag-darwin-arm64"
shasum -a 256 "$name" > "$name.sha256"
shasum -a 256 -c "$name.sha256"
```

Use a restricted staging download to repeat the browser-download walkthrough
above on Apple Silicon with quarantine intact. Require the exact version, a
successful plan and no trust warning. Publish the unchanged signed executable
and final `.sha256` together through the authorized release process and repeat
the check from the public release.

### Build from source

You need [Go](https://go.dev/dl/) 1.21+ to build from source.

```bash
git clone https://github.com/OMT-Global/machete.git
cd machete
make build        # builds dist/machete
make install      # optional: copies dist/machete to /usr/local/bin/machete
```

`./machete` at the repo root is a thin wrapper — it builds the Go binary
on first use and re-execs it for you, so you can just go.

## 🗺️ Commands

```
./machete plan       Show the setup plan without changing the machine
./machete setup --yes Apply the reviewed setup plan
./machete snapshot   Export current state to the active profile or --profile target
./machete schedule   Install a daily launchd agent that runs sync + update automatically
./machete track      Add one or more home-directory files to dotfiles/ and symlink them back into $HOME
./machete untrack    Remove one or more files from dotfiles/ and stop managing them
./machete uninstall  Dry-run or apply a reversible teardown of machete-managed home dotfile symlinks
./machete services   Start Homebrew services listed in defaults/brew-services.txt
./machete history    List rollback snapshot tags, newest first
./machete inventory  Report installed package managers and app-adoption guidance
./machete rollback   Restore the latest snapshot tag and re-apply setup
./machete verify     Checksum verification (unsupported)
./machete audit      Full-home audit (unsupported)
./machete update     Upgrade all Homebrew packages and clean up
./machete doctor     Check what's installed, symlinked, and in sync for the active profile
./machete diff       Compare the managed profile or selected dotfiles against live state
./machete sync       Pull latest repo changes and re-apply setup (idempotent)
./machete profile list
./machete profile create work
./machete defaults   Apply macOS system preferences from defaults/macos-defaults.sh
./machete defaults --init
                    Create defaults/macos-defaults.sh with an interactive preset picker
```

## 🔁 How It Works

```
Current Mac                   Git Repository              New Mac
┌──────────────────────┐      ┌──────────────────┐      ┌──────────────────────┐
│ ./machete snapshot   │ ───► │ Brewfile         │ ───► │ ./machete setup --yes│
│  - brew bundle dump  │      │ packages/        │      │  - Xcode CLI tools   │
│  - global pkg lists  │      │ dotfiles/        │      │  - Homebrew          │
│  - copy dotfiles     │      │ defaults/        │      │  - brew bundle       │
│                      │      │ mise.toml        │      │  - mise install      │
│  - brew services     │      │   brew-services  │      │  - global pkg restore│
│  - defaults template │      │   macos-defaults │      │  - brew services     │
│                      │      │                  │      │  - symlink dotfiles  │
│                      │      │                  │      │  - apply defaults    │
└──────────────────────┘      └──────────────────┘      └──────────────────────┘
```

One side captures, Git carries it, the other side restores. The boring,
predictable, beautiful part is that both sides run the same binary.

## 🚀 Quick Start

### On your current Mac (first time)

```bash
git clone https://github.com/OMT-Global/machete.git
cd machete
./machete snapshot                  # captures the default profile in the repo root
./machete snapshot --with-extensions
./machete profile create work
./machete snapshot --profile work   # captures a separate machine under profiles/work/
vim defaults/macos-defaults.sh      # customize your system preferences
git status --short
git diff --stat
git add Brewfile dotfiles defaults packages profiles
git commit -m "snapshot: $(date +%Y-%m-%d)" && git push
```

`setup`, `snapshot`, and `sync` quietly stash a rollback tag before they
touch state, named `snapshot/YYYY-MM-DDTHH-MM-SS`. If something goes
sideways, `./machete rollback` puts you back where you were.

> 🕵️ Before committing a snapshot, inspect `git status --short`,
> `git diff --stat`, and the full diff for private paths, API tokens,
> machine-local shell snippets, and personal identity fields that should
> stay out of a shared repo.

### On a new Mac

```bash
git clone https://github.com/OMT-Global/machete.git
cd machete
./machete plan
./machete setup --yes
```

Go make coffee. ☕ Come back to a fully provisioned machine.

### Day-to-day maintenance

```bash
./machete doctor     # see what's drifted
./machete diff       # compare live state before snapshotting
./machete diff .zshrc  # inspect only this tracked path
./machete doctor --profile work
./machete services   # start saved Homebrew services
./machete update     # upgrade all packages
./machete sync       # pull latest + re-apply
./machete track .config/ghostty/config
./machete untrack .vimrc
./machete history    # list rollback snapshots
./machete rollback   # restore the newest snapshot and re-apply setup
```

### Checking the managed profile

On macOS, `plan`, `doctor`, `diff` and `setup --yes` compare the same
merged Brewfile, selected profile's `mise.toml` and effective dotfiles.
A profile file overrides a base file with the same relative path. A missing
file, regular file or symlink to a different target needs attention.
`diff PATH ...` limits inspection to the specified tracked dotfiles.

- `plan` shows the proposed changes and exits 0 after a successful preview.
- `doctor` and `diff` exit 0 for a clean comparison or 2 for drift.
- `setup --yes` exits 0 on success. It runs Bundle with `--no-upgrade` only for
  missing dependencies, asks Mise to install only missing tools, and leaves
  correctly linked dotfiles alone. A repeat comparison reports no managed
  changes. Saved services and macOS defaults are separate setup steps.
- If setup requests Xcode Command Line Tools, it exits 1 because setup is
  incomplete. Finish the installation in macOS, then rerun the same setup
  command with the same profile. A request alone does not install the profile.
- Inspection errors and failed installs exit 1. Fix a failing check before
  retrying. An invalid manifest stops setup.

`verify` and `audit` exit 1 because checksum and full-home baselines are
unsupported. Use `doctor` to inspect the managed profile.

`./machete schedule` installs a per-user `launchd` plist in
`~/Library/LaunchAgents/` and a small runner script in
`~/.machete/schedule/<profile>/run.sh`. By default it runs daily at
`09:00` local time, calling `sync` and then `update` for the selected profile;
if `sync` fails, `update` does not run. Use `--hour` (0–23) and `--minute`
(0–59) to change the schedule, and `--profile` to select a profile.
The runner records the absolute path of the executable used to create the
schedule and the checked profile checkout directory. It uses that checkout as
its working directory and exports it as `MACHETE_REPO_DIR`, independent of the
agent's inherited environment. Keep the executable in a durable location;
after moving it or the checkout, rerun `schedule` with the intended executable,
checkout and profile to replace the saved paths.

To restore a specific snapshot, pass its tag:

```bash
./machete rollback snapshot/2026-04-22T09-30-00
```

## 📂 File Structure

```
machete/
  machete                  # thin shell wrapper that builds + runs the Go binary
  cmd/machete/             # Go entrypoint (main.go)
  pkg/                     # Go packages: brewfile, dotfiles, profiles, snapshot, ...
  Makefile                 # build, install, test, clean
  go.mod, go.sum           # Go module definition
  Brewfile                 # default-profile Homebrew packages and desktop apps
  mise.toml                # default-profile developer runtimes
  packages/                # default-profile global package snapshots
    npm-global.txt
    pip-global.txt
    cargo-global.txt
    vscode-extensions.txt  # VS Code-compatible editor extensions (opt-in snapshot)
  dotfiles/                # default-profile dotfiles, symlinked to $HOME by setup
    .zshrc
    .zprofile
    .gitconfig
    ...
  defaults/                # default-profile defaults
    macos-defaults.sh
    brew-services.txt
  profiles/
    base/
      Brewfile
      dotfiles/
    work/
      Brewfile
      dotfiles/
      packages/
      defaults/
        macos-defaults.sh
        brew-services.txt
```

## 👥 Profiles

`machete` supports multiple machine profiles in one repo — perfect for
the "personal laptop vs. work laptop vs. that experimental media server"
situation.

- `default` keeps the existing flat repo layout for backward compatibility.
- When `profiles/base/` exists, it is always applied first and named profiles layer on top of it.
- Named profiles live under `profiles/<name>/`.
- `--profile <name>` works with `plan`, `setup`, `snapshot`, `sync`, `doctor`, and `diff`.
- Explicit profile selections are stored in `~/.machete/profile` and reused on later commands. `plan`, `doctor`, `diff` and uninstall previews use the selection for that invocation only.

```bash
mkdir -p profiles/base
./machete profile create work
./machete snapshot --profile work
./machete doctor           # now uses the persisted work profile
./machete profile list
```

## 📦 Global Packages

## 🧰 Mise developer tools

`mise.toml` is the portable source of truth for developer runtimes such as Go,
Node, Python, Rust, Terraform, and Deno. `./machete setup` installs Mise through
Homebrew and uses `mise ls --project --missing --json` to select missing tools from the active profile before installation.
Mise is activated for zsh through the managed `.zshrc`.

Keep desktop applications and OS-level packages in the platform package manager:
Homebrew casks on macOS and `apt` on Ubuntu. `./machete inventory` reports the
installed package-manager state and provides the safe adoption workflow; add a
desktop application to the Brewfile only after confirming its cask.

## Ubuntu and Hetzner

The `ubuntu` profile uses `profiles/ubuntu/packages/apt.txt` for operating-system
packages, `profiles/ubuntu/defaults/systemd-services.txt` for enabled services,
and `profiles/ubuntu/mise.toml` for developer tools. On a fresh Ubuntu host,
Machete installs the apt baseline first, then bootstraps Mise at
`/usr/local/bin/mise` before applying the developer-tool manifest. On Ubuntu, review with
`./machete --profile ubuntu plan`, then apply as root with
`./machete --profile ubuntu setup --yes`.

Use `examples/hetzner/ubuntu-cloud-init.yaml` as a generic first-boot baseline
when creating a Hetzner Ubuntu server. It hardens SSH, enables UFW and baseline
services, and deliberately contains no account-specific keys, tokens, or apps.

`./machete snapshot` records user/global packages for:
- `npm -g` → `packages/npm-global.txt`
- `pip install --user` → `packages/pip-global.txt`
- `cargo install` → `packages/cargo-global.txt`

These lists are outside the managed profile comparison.

## 🔗 Dotfiles

Files in `dotfiles/` are **symlinked** (not copied) into `$HOME` by
`./machete setup`. This means:
- Editing `~/.zshrc` edits the repo file directly
- No manual syncing required
- `./machete snapshot` re-copies them if you add new dotfiles to track

To start tracking a new file, run `./machete track PATH`. This copies
`~/PATH` into `dotfiles/PATH` and replaces the home file with a symlink
back into the active profile. The original home file is backed up. If the
profile already contains different contents or permissions, track stops so
you can choose which copy to keep. Machete refuses non-portable paths such as auth
state, sessions, caches, `.env` files, SSH/GitHub/AWS/Kubernetes
credentials, and filenames that look token-, cookie-, credential-,
session-, or secret-bearing. (Yes, we will save you from yourself.)

To stop tracking a file, run `./machete untrack PATH`. A managed symlink
becomes a regular file in your home directory with the same contents and
permissions. If your home path already contains an independent regular
file or a link to one, Machete keeps that home entry and removes the repo
copy. A missing home path or a broken link stops the command and preserves
`dotfiles/PATH` for recovery.

To undo the machine-local dotfile install without touching the repo
copy, run `./machete uninstall --dotfiles` for a dry run, then
`./machete uninstall --dotfiles --apply` to remove repo-managed symlinks
and restore the newest `<file>.bak.<timestamp>` backup when one exists.
Setup backs up an existing regular file or foreign symlink before installing
a link. Repeated setup skips links already pointing to the effective profile
file. Uninstall skips independent files and links.

`./machete snapshot` refreshes portable files already tracked under
`dotfiles/` and skips any tracked path that matches the non-portable
denylist. On a brand-new repo with no tracked dotfiles yet, it still
seeds the default starter set (`.zshrc`, `.zprofile`, `.gitconfig`,
`.gitignore_global`, `.vimrc`) when those files exist.

> 🙈 Before publishing or sharing a machete repo, template personal
> identity fields in dotfiles such as `.gitconfig` and remove shell
> snippets that load local API tokens from the keychain or environment.

## ⚙️ macOS Defaults

`defaults/macos-defaults.sh` is generated on first `./machete snapshot`,
or any time with `./machete defaults --init`.
The preset picker offers:
- `minimal`: conservative Finder, dialog, and screenshot defaults
- `developer`: minimal defaults plus fast keyboard, power-user Finder, Dock, and Activity Monitor settings
- `privacy`: minimal defaults plus reduced ad personalization and web search leakage

After choosing a base preset, answer yes/no prompts to layer individual
settings. In non-interactive runs such as `CI=true`, machete skips
prompts and writes the safe `minimal` preset.

Edit it freely and re-run `./machete defaults` to apply changes.

## 🍺 Homebrew Services

`./machete snapshot` writes currently running Homebrew services to
`defaults/brew-services.txt`. `./machete setup` starts each saved
service after installing packages, and `./machete services` can re-run
that step by itself.

If a saved service is not installed, machete prints a warning and skips
it. `./machete doctor` reports the presence of the saved services file.

## ✏️ Editor Extensions

`./machete snapshot --with-extensions` writes extensions from the first
available VS Code-compatible CLI (`code`, `cursor`, or `codium`) to
`packages/vscode-extensions.txt`. When that file exists, `./machete
setup` installs each saved extension with the first available editor
CLI. If no supported editor CLI is installed, setup prints a warning
and continues. Editor extensions are outside the managed profile comparison.

## ✅ Requirements

- macOS (Intel or Apple Silicon)
- Git
- Go 1.21+ (to build the binary)
- Internet connection (for Homebrew)

## 🩹 Troubleshooting

- **Homebrew not found after install**: ensure `/opt/homebrew/bin` (Apple Silicon) or `/usr/local/bin` (Intel) is in your `PATH`.
- **Permission denied on `./machete`**: `chmod +x machete`.
- **`go: command not found` when running the wrapper**: install Go from [go.dev/dl](https://go.dev/dl/), or build elsewhere with `make build` and copy `dist/machete` over.
- **Symlink conflicts**: `./machete setup` backs up existing files to `<file>.bak.<timestamp>` before symlinking.
- **Back out a setup run**: `./machete uninstall --dotfiles` shows which repo-managed symlinks would be removed; add `--apply` to perform the teardown. It does not uninstall Homebrew packages, clear caches, or restore shell history.

## 🔒 Privacy

Do not commit private keys, SSH configs, auth files, shell history,
session state, cache directories, local Claude/Codex worktrees, or
files that contain tokens, passwords, cookies, or machine-local secrets.
Keep local tool state such as `.claude/` and `.codex/` out of the repo
unless you have separated a small, portable scaffold from generated
runtime data.

The bootstrap docs under `docs/bootstrap/` are maintainer/operator notes
for this repository. They are not required for normal public `machete`
usage.

## 📜 License

MIT. Use it, fork it, swing it around. Just don't blame us if you `rm -rf` something important. 🪦
