# Releasing

This guide is for maintainers.

## Versions

| Change | Version |
| --- | --- |
| Commands, config, labels, JSON events or exit codes change in a way that users must adapt to | Major, such as `2.0.0` |
| New features that keep existing setups working | Minor, such as `1.1.0` |
| Fixes only | Patch, such as `1.0.1` |

## What gets published

| Trigger | Image tags | GitHub release |
| --- | --- | --- |
| Push to `main` | `edge` | None |
| Tag `v1.2.3` | `v1.2.3`, `v1.2`, `latest` | Binaries for Linux on amd64 and arm64, with checksums |

A tag with a suffix such as `v1.2.3-rc.1` is marked as a pre-release.

## Release

1. Merge all pull requests of the release and wait until the checks on `main` pass.
2. Try the `edge` image on a real host: `conba run`, then a restore into an empty directory.
3. Check that the job **Release Build** passed on `main`. It builds the archives and images
   like the release does, without publishing them. `task release:snapshot` does the same locally.
4. Create a signed tag on `main`:

   ```sh
   git switch main
   git pull
   git tag -s v1.2.3 -m "v1.2.3"
   git push origin v1.2.3
   ```

5. Wait for the workflow **Release**, then read the notes of the GitHub release. Describe every
   breaking change and what users have to do.
6. Run `docker run --rm ghcr.io/lazybytez/conba:v1.2.3 version` to check the image.

Do not move a published tag. If something is wrong, release the next patch version.
