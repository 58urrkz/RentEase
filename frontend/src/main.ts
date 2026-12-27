import { createApp } from "vue";
import "element-plus/es/components/message/style/css";
import "./styles/style.css";
const titles: Record<string, string> = {
  "/listing": "预约看房",
  "/admin": "运营后台",
  "/landlord": "房东工作台",
  "/tenant": "租客服务",
  "/trial": "体验收租",
  "/help": "帮助中心",
};
if (
  document.documentElement.dataset.site === "public" ||
  titles[location.pathname]
)
  document.title = "租易居 · " + (titles[location.pathname] || "出租房管理");
function entry() {
  if (location.pathname === "/listing") return import("./views/site/ListingView.vue");
  if (document.documentElement.dataset.site === "public")
    return import("./views/site/PublicSite.vue");
  if (location.pathname === "/admin") return import("./views/admin/Operations.vue");
  if (location.pathname === "/tenant") return import("./views/resident/ResidentView.vue");
  return import("./App.vue");
}

// A tab can outlive a deployment. Never reload automatically over an open form.
function offerReload() {
  if (document.getElementById("asset-alert")) return;
  const alert = document.createElement("div");
  alert.id = "asset-alert";
  alert.setAttribute("role", "alert");
  alert.textContent = "部分页面资源未能加载。请先保留未提交的内容，再检查网络并刷新。";
  const retry = document.createElement("button");
  retry.className = "primary";
  retry.textContent = "重新加载";
  retry.onclick = () => location.reload();
  alert.append(retry);
  document.body.append(alert);
}
window.addEventListener("vite:preloadError", offerReload);
entry().then(({ default: page }) => createApp(page).mount("#app"), offerReload);
if (import.meta.env.PROD && "serviceWorker" in navigator)
  navigator.serviceWorker
    .register("/sw.js")
    .catch(() => console.warn("需要受信任的本地证书才能安装应用"));
