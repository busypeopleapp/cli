# packaging

What releases bp: [`goreleaser.yaml`](goreleaser.yaml) builds the archives, the deb and rpm packages, the checksums and the files of the package channels; [`completions.sh`](completions.sh) writes the completion scripts they hold, and [`cmd/reference`](../cmd/reference/README.md) their man pages. [`sign-windows.sh`](sign-windows.sh) signs `bp.exe`, [`signing-key.sh`](signing-key.sh) prepares the key that signs the rpm packages and the checksums, [`sign-checksums.sh`](sign-checksums.sh) signs the checksums, [`busypeople.asc`](busypeople.asc) is the public key, and [`repository.sh`](repository.sh) builds the apt and rpm repositories.

## Usage

```bash
make snapshot         # everything into dist/, nothing published
make packages-check   # the signed Linux packages, installed in Debian and Fedora containers, and the signed checksums
```

The publish workflow (`.github/workflows/publish.yml`) runs it for real when a release is tagged.

The macOS binaries are released unsigned for now: macOS blocks one downloaded with a browser until its user allows it (see the main [README](../README.md#install)). Homebrew only quarantines the downloads of casks, so its formula of bp runs as it is.

## Signing bp.exe

GoReleaser runs `sign-windows.sh` on each binary it has built, before it makes the archives and the checksums. It signs `bp.exe` (amd64 and arm64) with [Azure Artifact Signing](https://learn.microsoft.com/azure/artifact-signing/) through [jsign](https://ebourg.github.io/jsign/), and does nothing without `AZURE_SIGNING_TOKEN`: `make snapshot` gives unsigned files.

No key or password is stored: the publish workflow signs in to Azure with GitHub's identity token. It needs, once:

1. In Azure, an Artifact Signing account with a certificate profile, and an app registration with the role "Artifact Signing Certificate Profile Signer" on that profile.
2. On GitHub, an environment named `release` in the repository, limited to the tags `v*`.
3. In the app registration, a federated credential for GitHub Actions: this repository, entity type "Environment", name `release`. Its subject can contain the ids of the owner and of the repository, so a repository created again needs a new one.
4. In the `release` environment, these variables:

| Variable                 | Value                                        |
|--------------------------|----------------------------------------------|
| `AZURE_CLIENT_ID`        | The app registration's client id             |
| `AZURE_TENANT_ID`        | Its tenant's id                              |
| `AZURE_SUBSCRIPTION_ID`  | The id of the signing account's subscription |
| `AZURE_SIGNING_ENDPOINT` | `https://<region>.codesigning.azure.net`     |
| `AZURE_SIGNING_ACCOUNT`  | The name of the Artifact Signing account     |
| `AZURE_SIGNING_PROFILE`  | The name of its certificate profile          |

Without `AZURE_CLIENT_ID`, the release is made with an unsigned `bp.exe`. With it, a signing that fails stops the release before anything is published.

To check a released `bp.exe`, in PowerShell on Windows: `Status` must be `Valid`, and the certificate BusyPeople's.

```powershell
Get-AuthenticodeSignature .\bp.exe | Format-List Status, SignerCertificate, TimeStamperCertificate
```

SmartScreen can still warn about the first releases: its trust builds up with downloads.

## Signing the Linux packages and the checksums

The rpm packages are signed with GPG. A deb is not signed itself: apt checks the signature of the repository it comes from. `sign-checksums.sh` signs `checksums.txt` with the same key, into `checksums.txt.asc`: it covers every file of the release, and the main [README](../README.md#install) says how to check it. The publish workflow needs two secrets in the `release` environment:

| Secret            | Value                                                                                            |
|-------------------|--------------------------------------------------------------------------------------------------|
| `GPG_SIGNING_KEY` | The armored signing subkey, without the primary key: `gpg --armor --export-secret-subkeys <key>` |
| `GPG_PASSPHRASE`  | Its passphrase                                                                                   |

`signing-key.sh` writes the subkey into a temporary file without its passphrase, since nfpm, which makes the packages, can't unlock a subkey whose primary key is not there. The workflow deletes the file once GoReleaser is done. Without `GPG_SIGNING_KEY`, the rpm packages and the checksums are released unsigned; with a key that can't sign, or that is not in `busypeople.asc`, the release stops before anything is published. After a change of key or subkey, export it again: `gpg --armor --export-options export-minimal --export <key> > packaging/busypeople.asc`.

## The apt and rpm repositories

`repository.sh` makes a folder of static files that any web server can serve: the packages, their signed indexes, the public key and the settings users install. It refuses an rpm that is not signed with the same key. Run on the folder of the previous release, it adds the new packages to it.

```bash
GPG_SIGNING_KEY="$(cat subkey.asc)" GPG_PASSPHRASE=... packaging/signing-key.sh signing.asc
GPG_KEY_FILE=signing.asc packaging/repository.sh dist repository https://packages.example.com
```

It needs Linux, with `gpg`, `apt-utils`, `createrepo-c` and `rpm`. No workflow of this repository runs it: the repositories are published from one of their own, on GitHub Pages, once a release is out.

Users then install bp with its signatures checked, on Debian and Ubuntu:

```bash
sudo curl -fsSL -o /etc/apt/keyrings/busypeople.asc https://packages.example.com/busypeople.asc
sudo curl -fsSL -o /etc/apt/sources.list.d/busypeople.sources https://packages.example.com/deb/busypeople.sources
sudo apt update && sudo apt install bp
```

And on Fedora:

```bash
sudo curl -fsSL -o /etc/yum.repos.d/busypeople.repo https://packages.example.com/rpm/busypeople.repo
sudo dnf install bp
```

## Channels

GoReleaser writes the files of each channel into `dist/`, and publishes none: each has `skip_upload: true`.

Homebrew needs nothing here: [`busypeopleapp/homebrew-tap`](https://github.com/busypeopleapp/homebrew-tap) looks for new releases by itself, checks the attestations of the archives and updates its formula. It relies on the names of the archives, on what they hold (`bp`, `man/`, `completions/`, `third_party_licenses/`) and on what `bp version` prints: change them there too.

| Channel  | In `goreleaser.yaml` | Users run                                                                                            | Needs first                                                                                                                                  |
|----------|----------------------|------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------|
| Scoop    | `scoops`             | `scoop bucket add busypeople https://github.com/busypeopleapp/scoop-bucket`, then `scoop install bp` | The repository `busypeopleapp/scoop-bucket`, and a token that can push to it                                                                 |
| winget   | `winget`             | `winget install BusyPeople.bp`                                                                       | A fork of `microsoft/winget-pkgs` in `busypeopleapp`, and a token that can push to it and open pull requests: Microsoft reviews each version |
| AUR      | `aurs`               | `yay -S busypeople-bin`                                                                              | An AUR account and its SSH key (`private_key`). The name `bp-bin` is another tool's                                                          |

To open a channel, once what it needs exists:

1. Store its token or key as a secret of the repository, and give it to GoReleaser in the publish workflow (`env`).
2. Name it in the channel: `token: '{{ .Env.THE_SECRET }}'` under `repository`, or `private_key` for the AUR.
3. Set `skip_upload` to `auto`, which publishes the releases but not the pre-releases.
