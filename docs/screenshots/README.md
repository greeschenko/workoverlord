# README screenshots

Generated from a throwaway demo database — no personal data.

```sh
make screenshots
```

This builds the binary, starts it on port 8794 with `/tmp/wo-shots.db`, seeds
the demo graph through the public API, captures the seven PNGs at 1440×900
(deviceScaleFactor 2), and (when `ffmpeg` is installed) cycles them into
`demo.gif`.

| File | State |
|---|---|
| `overview.png` | map with a task selected and the detail panel open |
| `now.png` | `W` scheduler projection with reasons and scores |
| `ai.png` | AI proposals dialog with tier-pruned context/apply |
| `search.png` | `/` search over titles, types and tags |
| `palette.png` | `:` command palette filtered to creation commands |
| `properties.png` | `P` type/privacy picker for a task |
| `editor.png` | markdown body editor in vim insert mode |
| `demo.gif` | the seven states, 2.5 s each |

The generator lives in `client/screenshots/`; it is intentionally separate
from the acceptance suite (`make acceptance`).
