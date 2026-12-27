import { execFileSync } from "node:child_process";
import { readdirSync } from "node:fs";
import { relative, resolve, sep } from "node:path";

// Build the precompiled Docker payload from Rollup's actual output, never a
// recursive copy of a potentially reused dist directory.
let publicDir, target;
/** @type {import("vite").Plugin} */
const releaseArchive = {
  name: "rentease-release-archive",
  apply: "build",
  configResolved(config) {
    publicDir = config.publicDir;
    target = resolve(config.root, "dist.tar");
  },
  writeBundle({ dir }, bundle) {
    const files = Object.keys(bundle);
    for (const file of readdirSync(publicDir, { recursive: true, withFileTypes: true })) {
      if (file.isFile()) {
        const path = relative(publicDir, resolve(file.parentPath, file.name));
        files.push(path.split(sep).join("/"));
      }
    }
    if (!files.includes("index.html")) throw new Error("Missing front-end entry");
    execFileSync("tar", ["-cf", target, ...files.sort().map((name) => "./" + name)], {
      cwd: dir,
      windowsHide: true,
    });
  },
};
export default releaseArchive;
