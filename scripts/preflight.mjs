import { randomBytes } from "node:crypto";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { isAbsolute, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const project = "rentease-staging";
const file = ".local/staging.env";
const operators = ".local/staging-operators.json";
const backup = ".local/staging-backups";
function requireCheck(ok, message) {
  if (!ok) throw Error(message);
}
function seed() {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  return Array.from(randomBytes(32), (n) => alphabet[n & 31]).join("");
}

// Deliberately limited to the local rehearsal. Never generate internet-facing settings.
export function prepare(folder) {
  const paths = [file, operators, backup].map((p) => join(folder, p));
  requireCheck(paths.every((p) => !existsSync(p)), "已有预发布文件或备份目录，拒绝覆盖");
  const [settings, keys, directory] = paths;
  mkdirSync(directory, { recursive: true, mode: 0o700 });
  const secret = () => randomBytes(32).toString("hex");
  const opts = { mode: 0o600, flag: "wx" };
  writeFileSync(settings, [
    "DOMAIN=localhost", "BIND=127.0.0.1", "HTTPS_PORT=8443",
    "DB_PASSWORD=" + secret(), "SETUP_CODE=" + secret(),
    "RENT_TOTP_OPS=" + seed(), "RENT_TOTP_SUPPORT=" + seed(),
    "PLATFORM_BACKUP_PATH='" + directory.replaceAll("\\", "/").replaceAll("'", "\\'") + "'",
    "",
  ].join("\n"), opts);
  writeFileSync(keys, JSON.stringify({ Admin: secret(), Support: secret() }) + "\n", opts);
}

export function verify(config, keys, expectedBackup) {
  const { app, db, web, backup: archive } = config.services;
  const e = app.environment;
  requireCheck(config.name === project && Object.values(config.volumes).every(
    (v) => v.name.startsWith(project + "_") && !v.external), "卷必须属于独立预发布项目");
  requireCheck([app, db, archive].every((s) => !s.ports?.length && !s.network_mode)
    && web.ports?.length === 1 && web.ports[0].host_ip === "127.0.0.1"
    && web.ports[0].target === 443 && String(web.ports[0].published) === "8443"
    && web.environment.DOMAIN === "localhost", "仅允许本机 8443 端口连接 Caddy");
  requireCheck(e.SECURE === "1" && e.RENT_PLATFORM === "1" && e.RENT_BEHIND_CADDY === "1"
    && e.RENT_SIMULATE_PAYMENTS === "0" && e.RENT_DEMO === "0", "预发布模式配置异常");
  const password = db.environment.MYSQL_PASSWORD;
  const secrets = [password, e.SETUP_CODE, e.RENT_TOTP_OPS, e.RENT_TOTP_SUPPORT, keys.Admin, keys.Support];
  requireCheck(secrets.every((s) => typeof s === "string" && s.length >= 24)
    && new Set(secrets).size === secrets.length
    && [e.RENT_TOTP_OPS, e.RENT_TOTP_SUPPORT].every((s) => /^[A-Z2-7]{32}$/.test(s)),
    "请检查独立密码和两组动态码密钥");
  requireCheck(e.MYSQL_DSN === "rent:" + password + "@tcp(db:3306)/rent"
    && archive.environment.MYSQL_PWD === password && archive.environment.RENT_PLATFORM === "1",
    "应用、备份和数据库配置不一致");
  const mount = archive.volumes.find((v) => v.target === "/backup");
  requireCheck(mount?.type === "bind" && !mount.read_only && isAbsolute(mount.source)
    && resolve(mount.source) === resolve(expectedBackup)
    && realpathSync(expectedBackup) === resolve(expectedBackup), "备份须使用本机独立预发布目录");
  requireCheck([app, db, archive].every((s) => s.healthcheck?.test?.length && !s.healthcheck.disable)
    && web.depends_on.app.condition === "service_healthy", "缺少服务健康检查");
}

export function check(folder) {
  const envFile = join(folder, file);
  const keys = join(folder, operators);
  requireCheck(existsSync(envFile) && existsSync(keys), "请先运行 node scripts/preflight.mjs --init");
  const args = ["compose", "--env-file", envFile, "-p", project, "-f", "deploy/compose.yaml",
    "-f", "deploy/compose.staging.yaml", "config", "--format", "json"];
  const result = spawnSync("docker", args, { cwd: root, windowsHide: true, encoding: "utf8", timeout: 30000 });
  requireCheck(result.status === 0, "Compose 配置解析失败，检查 Docker 和预发布环境变量");
  let config, credentials;
  try {
    config = JSON.parse(result.stdout);
    credentials = JSON.parse(readFileSync(keys, "utf8"));
  } catch {
    throw Error("预发布配置或账号文件格式无效");
  }
  verify(config, credentials, join(folder, backup));
  const raw = readFileSync(envFile, "utf8");
  const settings = config.services.app.environment;
  for (const [key, value] of Object.entries({
    DB_PASSWORD: config.services.db.environment.MYSQL_PASSWORD,
    SETUP_CODE: settings.SETUP_CODE, RENT_TOTP_OPS: settings.RENT_TOTP_OPS,
    RENT_TOTP_SUPPORT: settings.RENT_TOTP_SUPPORT,
  })) requireCheck(raw.split(/\r?\n/).includes(key + "=" + value), "检测到外部环境覆盖预发布凭据");
  return { config, credentials };
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  try {
    const args = process.argv.slice(2);
    requireCheck(!args.length || (args.length === 1 && args[0] === "--init"), "参数仅支持 --init");
    if (args.length) prepare(root);
    check(root);
    console.log("本地预发布配置通过。未启动服务、迁移数据或验证公网。");
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
