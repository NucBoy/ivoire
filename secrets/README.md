# Production keys

`production.yaml` contains two independent Ed25519 seeds encrypted with SOPS.
Keep the age identity outside the repository. Only the public keys belong in `src/product/product.fm`.

- `LICENSE_PRIVATE_KEY` signs licences in the licence Worker. It is not a registry key.
- `UPDATE_SIGNING_KEY` signs manifests in the protected release job. Store this value in GitHub Actions under the same name.

Do not pass either seed as a command argument or print it in a build log.
