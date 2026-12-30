# APT repository

Releases are published as deb packages plus a real APT repository served
by **GitHub Pages from the `gh-pages` branch** — no GitHub Pages site
code, no third-party hosting, and consumers get updates with a plain
`apt update`.

## How it works

Pushing a tag `v*` runs `.github/workflows/publish.yml`:

1. `goreleaser` builds binaries and `.deb` packages (amd64 + arm64) and
   creates the GitHub release.
2. The workflow then checks out the `gh-pages` branch (created on the
   first release), copies the new `.deb` files into
   `pool/main/l/linkrr/` — **previous versions stay in the pool** — and
   regenerates the classic repository layout:

   ```
   pool/main/l/linkrr/linkrr_1.2.3_amd64.deb
   dists/stable/Release
   dists/stable/InRelease, Release.gpg        (when signed)
   dists/stable/main/binary-amd64/Packages[.gz]
   dists/stable/main/binary-arm64/Packages[.gz]
   linkrr.asc                                 (when signed)
   .nojekyll
   ```

   and force-pushes it to `gh-pages`.
3. The workflow also tries to enable GitHub Pages (branch `gh-pages`,
   root path) via the API; if the repository already has Pages
   configured differently, enable it manually in
   *Settings → Pages → Build and deployment → Source: Deploy from a
   branch → gh-pages / (root)*.

Result: `https://<owner>.github.io/<repo>` is a live APT repository, and
every release refreshes it — `apt update && apt upgrade` on user
machines picks up new versions automatically.

## Consumers

One-liner (Debian/Ubuntu, adds the repository and installs):

```
curl -fsSL https://raw.githubusercontent.com/fragoler/linkrr/main/install.sh | sh -s -- --repo
```

Or manually. If the repository is signed:

```
sudo mkdir -p /etc/apt/keyrings
curl -fsSL https://fragoler.github.io/linkrr/linkrr.asc \
  | sudo gpg --dearmor -o /etc/apt/keyrings/linkrr.gpg
echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/linkrr.gpg] https://fragoler.github.io/linkrr stable main" \
  | sudo tee /etc/apt/sources.list.d/linkrr.list
sudo apt update && sudo apt install linkrr
```

If unsigned (no `Release.gpg` on the Pages site), use `trusted=yes`
instead of `signed-by`:

```
echo "deb [arch=amd64 trusted=yes] https://fragoler.github.io/linkrr stable main" \
  | sudo tee /etc/apt/sources.list.d/linkrr.list
```

`install.sh --repo` performs this detection automatically; plain
`./install.sh` just installs the latest deb/binary from the releases
page without adding a repository.

## Signing setup (maintainers)

Generate a key and add two repository secrets:

- `APT_GPG_PRIVATE_KEY` — armored private key (`gpg --armor --export-secret-keys`)
- `APT_GPG_PASSPHRASE` — optional, only when the key has a passphrase

The workflow imports the key, clear-signs `InRelease`, detached-signs
`Release.gpg` and publishes the armored public key as `linkrr.asc`.
Without the secret the workflow silently publishes an unsigned
repository.

## Notes

- The `gh-pages` branch contains only repository metadata and debs;
  never develop against it.
- Old versions stay in `pool/` on purpose: pinning
  (`apt install linkrr=1.2.2`) keeps working.
- After Pages is first enabled the site may need a minute before the
  first `apt update` succeeds.
