# Profile Descriptor Registry TODO

## Current state (V0.3)

`internal/app.DefaultProfileDescriptors()` is still hardcoded compatibility scaffolding for GUI/backend integration.

This was kept intentionally to avoid risky late-cycle refactors before Privacy Core.

## Planned follow-up

Move profile descriptors to profile registry/factories so descriptor metadata is owned by each profile implementation.

Target design:

- Descriptor contract lives with profile runtime/factory interfaces.
- `internal/app` and GUI query descriptors from registry/provider, not hardcoded slices.
- Stability flags and capabilities are declared once per profile source.

## Why this is deferred

- Avoid mixing descriptor architecture work with critical V0.3 runtime/security fixes.
- Keep current behavior stable before Privacy Core branch starts.

## Tracking note

Treat this as a pre-Privacy-Core technical debt item and schedule it as an early Privacy-Core-adjacent infrastructure task.
