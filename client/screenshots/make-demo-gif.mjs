// Builds docs/screenshots/demo.gif from the five static screenshots. Kept
// deliberately optional: if ffmpeg is not installed, the PNG gallery still
// works and this script just skips the animated tour.
import { copyFileSync, existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(here, "../../docs/screenshots");
const frames = ["overview", "now", "ai", "search", "palette", "properties", "editor"];

const probe = spawnSync("ffmpeg", ["-version"], { stdio: "ignore" });
if (probe.status !== 0) {
  console.warn("ffmpeg not found — static screenshots are ready; skipping demo.gif");
  process.exit(0);
}

for (const frame of frames) {
  const file = path.join(outDir, `${frame}.png`);
  if (!existsSync(file)) {
    console.error(`missing screenshot: ${file}`);
    process.exit(1);
  }
}

const tmp = mkdtempSync(path.join(tmpdir(), "wo-gif-"));
try {
  frames.forEach((frame, i) => {
    copyFileSync(
      path.join(outDir, `${frame}.png`),
      path.join(tmp, `frame-${String(i + 1).padStart(2, "0")}.png`),
    );
  });

  const result = spawnSync(
    "ffmpeg",
    [
      "-y",
      "-hide_banner",
      "-loglevel", "error",
      "-framerate", "1/2.5",
      "-i", path.join(tmp, "frame-%02d.png"),
      "-vf",
      "scale=1200:-1:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=128:stats_mode=full[p];[s1][p]paletteuse=dither=bayer:bayer_scale=3",
      "-loop", "0",
      path.join(outDir, "demo.gif"),
    ],
    { stdio: "inherit" },
  );
  if (result.status !== 0) process.exit(result.status ?? 1);
  console.log(`wrote ${path.join(outDir, "demo.gif")}`);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
