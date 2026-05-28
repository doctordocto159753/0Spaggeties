# shared_access

This directory holds the per-friend bundles produced by `share-reality`.

Files here are operator-only. They are kept under `.gitignore` patterns;
real `client.json`, `vless.uri`, and `manifest.json` files must never be
committed to source control.

The manifest stores only hashes of issued UUIDs and configs so the
directory is safe to keep on operator machines with full-disk encryption.
