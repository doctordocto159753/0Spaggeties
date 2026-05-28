# Privacy Core Wire Notes

Wire version `pc_v1` uses a fixed authenticated frame header followed by key id, session id, and AEAD ciphertext.

Associated data binds:

- magic and wire version
- frame type and flags
- key id
- session id
- sequence number
- ciphertext length
- profile
- purpose

Nonce construction is deterministic per direction and sequence number. Direction keys are separated by HKDF info and are not reused across send/receive directions.

`ERROR` and `REKEY` are reserved in the type registry but are not stable product features in this build.

