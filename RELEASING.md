# Releasing

Every release is built once, on a maintainer's machine, because the plugin pins the archives' checksums (docs/adr/0009-verified-distribution.md).

1. Set the version in `plugin/.claude-plugin/plugin.json` and add the CHANGELOG entry; commit.
2. `./scripts/check.sh`
3. (0.3.0 only, done once) Rename the GitHub repository `claudeforge` to `steelgate` before publishing, then `git remote set-url origin https://github.com/MohammedAhmedHosein/steelgate.git`. **Never create a new repository named `claudeforge` in this account**: GitHub's redirect from the old name is what lets 0.2.x installs, launchers and `claudeforge update` reach Steelgate.
4. `scripts/release-local.sh <version>` builds `dist/<version>/` (six `steelgate_*` archives, six `claudeforge_*` bridge archives holding the same program, and `checksums.txt` listing all twelve) and copies all twelve checksums to `plugin/checksums.txt` (the launcher reads its own `steelgate_` entry; the signing workflow compares the whole file with the published one). The bridge archives let `claudeforge update` from 0.2.x find its file; publish them with every release until 0.5.0.
5. Commit `plugin/checksums.txt`, then tag that commit: `git tag -a v<version> -m "Steelgate <version>"`.
6. Push the tag and publish the release with exactly the files from step 4:
   `gh release create v<version> dist/<version>/steelgate_* dist/<version>/claudeforge_* dist/<version>/checksums.txt --title "Steelgate <version>" --notes-file <notes>`
7. Merge to `main` only after the release is published: the marketplace serves the plugin from `main`, and a plugin whose release does not exist yet cannot install its program.
8. When GitHub Actions is available, add the cosign signature by running the `sign-release` workflow from the tag itself (the installers check that the signature names the tag): `gh workflow run sign-release --ref v<version> -f tag=v<version>`.

The test `TestPinnedChecksumsMatchThePluginVersion` fails while `plugin/checksums.txt` does not name all six archives of the plugin's version.
