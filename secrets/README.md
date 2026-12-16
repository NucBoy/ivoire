# Production keys

`production.yaml` contains two independent Ed25519 seeds encrypted with SOPS.
Keep the age identity outside the repository. Only the public keys belong in `src/product/product.fm`.

- `LICENSE_PRIVATE_KEY` signs licences in the licence Worker. It is not a registry key.
- `UPDATE_SIGNING_KEY` signs manifests in the protected release job. Store this value in GitHub Actions under the same name.
- `PADDLE_API_KEY` reads customer details. Rotate it with the other Froment licence services.
- `PADDLE_WEBHOOK_SECRET` verifies notifications for the Ivoire destination only.

Do not pass either seed as a command argument or print it in a build log.

## Checkout

Paddle product `pro_01m9z63j9venscqzajww2p9866` is the Ivoire Personal License.
Its one-time price is €29 including tax. Run the commands in the development shell.

1. Check the existing price under **Catalog → Products → Ivoire Personal License**.
2. Verify that its ID matches `SHOP.price_id` in `tools/shop/main.fm`.
3. Generate the production price mapping with `./build/ivoiretool worker`.
4. Copy `build/ivoire.jsonc` to Trame's `licence-worker/products/ivoire.jsonc`.
5. Subscribe the Ivoire endpoint at `https://ivoire-licence.sacha-42a.workers.dev/paddle/webhook` to `transaction.completed`.
6. Store the destination's `PADDLE_WEBHOOK_SECRET` and a customer-read-only `PADDLE_API_KEY` in SOPS.
7. Export only the Worker secrets to a Git-ignored file with `./build/ivoiretool licence secrets secrets/production.yaml build/worker.env`.
8. In Trame's `licence-worker`, use the deployment account with Workers Scripts and Workers KV write access.
   Run `pnpm exec wrangler deploy -c products/ivoire.jsonc --env="" --secrets-file /absolute/path/to/build/worker.env`.
   Remove the exported file after deployment, including after a failed deployment.
9. Verify `/health`, delivery by email and offline activation before enabling checkout.
10. Set the public client token in `tools/shop/main.fm`. Run `./build/ivoiretool site`.
