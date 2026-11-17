# Legacy lakehouse UI (production reference, not routed)

This folder is a copy of the production Vue + Ant Design Vue application
(`../../../../frontend/src`, v58 baseline). It is kept as a **read-only reference**
for migrating page content into the Vben page modules under
`apps/web-antd/src/views/lakehouse`.

The former attempt that mounted these screens directly under the Vben router was
reverted: the product surface must stay on the Vben Admin shell, layout and Ant
Design Vue component system, not the old custom skin.

## What was added on top of the verbatim copy

| File | Why |
| --- | --- |
| `auth.ts` | Re-exports `#/auth` so the copied API client and the Vben auth store share one session/tenant context if a module needs it. |
| `api/` | Same `api/client.ts` as production (all `/api/v1` endpoints) plus the local mock adapter. |
| `mocks/` | Production mock datasets referenced by `api/mock.ts`. |
| `styles/` | Per-page stylesheets imported by the legacy views. |
| `assets/` | Brand assets used by the legacy views. |

Files that do not pass Vben's stricter compiler flags carry a `// @ts-nocheck`
marker. Do not add features here.

## How content is migrated

1. Compare the production view with the existing Vben page in `src/views/lakehouse`.
2. Port the missing content and interactions into the Vben page using Vben
   `Page`/Ant Design Vue cards, tables, drawers and forms.
3. Keep the production information architecture (hero, stat cards, panels,
   tabs, table columns, actions) but render it with Vben components.
4. Do not import legacy CSS classes or the legacy layout into the running app.
5. Delete the corresponding legacy reference copy only in a separate cleanup
   change after the Vben page has parity.
