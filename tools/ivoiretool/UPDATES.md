# Signed releases

Ivoire follows the `stable` channel of the latest GitHub release of `sachahjkl/ivoire`.
The signed manifest binds the product, version, platform, channel, file name, size and SHA-256 digest.
A mirror must provide the same files. Changing the address does not change the key or channel.

## Trust key

Use the Linux development shell to sign both platforms. Build `ivoiretool` with `formula build tools/ivoiretool -o build/ivoiretool` in a checkout with a `build` directory.

1. Use the existing Ivoire update key. Keep it separate from the licence key.
2. If the product has never had a key, set `umask 077`. Run `./build/ivoiretool update keygen <private-file>` once. Specify an absolute path in a private directory outside Git.
3. Store the file contents as the protected release secret `UPDATE_SIGNING_KEY` (32 Ed25519 seed bytes, unpadded base64url).
4. Give only the signing job access to that environment variable. Run `./build/ivoiretool update pubkey` to print the public key.
5. Set `UPDATE.public_key` in `src/product/product.fm` to that public key before building the archives.

Builds without a public key need a manual replacement. They cannot acquire trust through the update channel.
Keep the same key across versions. A new key cannot authenticate an update to old clients.

## Release files

Set `VERSION` to a higher `X.Y.Z` before each release. Build and test the distribution on Linux and Windows.
Take the final executables from the portable archives after stripping and any Windows code signing.
Keep the archives for first installs. The updater replaces only the executable.
If the new executable requires different audio banks or runtime files, withhold its manifest and distribute the full archive.

For version `0.1.0`, name the executables as shown below. Run these commands from the repository root.

```sh
./build/ivoiretool update manifest ivoire-0.1.0-linux-x64 0.1.0 stable update-linux-x64-stable.json
./build/ivoiretool update manifest ivoire-0.1.0-windows-x64.exe 0.1.0 stable update-windows-x64-stable.json
```

Each command signs the manifest and verifies the signature against the embedded key.
If either command fails, discard the output. Verify the staged manifests again without the secret:

```sh
./build/ivoiretool update verify update-linux-x64-stable.json stable
./build/ivoiretool update verify update-windows-x64-stable.json stable
```

Check each executable against its manifest's size and SHA-256. Add both executables, both manifests and both `.json.sig` files to the draft release.
Mark the release as latest only after all assets are present. Keep bank releases and previews out of `latest`.

For a future channel, define its own folder and channel name in the client and signing tool first.
Sign a separate manifest for that channel. Renaming a stable manifest invalidates the channel check.
