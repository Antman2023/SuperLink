const messages = {
  tagline: {"zh": "跨盘迁移文件夹，保留原有访问路径。", "en": "Move folders across drives and keep the original paths."},
  source: {"zh": "源目录", "en": "Source folder"},
  drop: {"zh": "支持拖入文件夹", "en": "Drop a folder here"},
  sourceHint: {"zh": "选择要迁移的文件夹", "en": "Choose a folder to move"},
  browseSource: {"zh": "浏览源目录", "en": "Browse for a source folder"},
  browse: {"zh": "浏览", "en": "Browse"},
  destination: {"zh": "保存位置", "en": "Destination"},
  space: {"zh": "请选择空间充足的磁盘或文件夹", "en": "Choose a drive or folder with enough space"},
  destinationHint: {"zh": "选择目标磁盘或文件夹", "en": "Choose a destination drive or folder"},
  browseDestination: {"zh": "浏览保存位置", "en": "Browse for a destination"},
  path: {"zh": "最终路径", "en": "Final path"},
  empty: {"zh": "检查路径后显示", "en": "Check paths to preview the destination"},
  warning: {"zh": "迁移前请关闭使用源目录的应用。", "en": "Close apps using the source folder before moving it."},
  check: {"zh": "检查路径", "en": "Check paths"},
  cancel: {"zh": "取消迁移", "en": "Cancel move"},
  progress: {"zh": "迁移进度", "en": "Move progress"},
  backup: {"zh": "临时备份路径", "en": "Temporary backup"},
  confirm: {"zh": "确认迁移", "en": "Confirm move"},
  review: {"zh": "请确认源目录和最终目标。验证目录联接后，SuperLink 会清理源目录的临时备份。", "en": "Review the source and destination. SuperLink will remove the temporary backup after verifying the directory junction."},
  final: {"zh": "最终目标路径", "en": "Final destination"},
  back: {"zh": "返回", "en": "Back"},
  copying: {"zh": "正在复制源目录", "en": "Copying files"},
  switching: {"zh": "正在复查源目录并创建目录联接", "en": "Verifying the source and creating the junction"},
  cleaning: {"zh": "正在清理临时备份", "en": "Removing the temporary backup"},
  another: {"zh": "迁移其他目录", "en": "Move another folder"},
  start: {"zh": "开始迁移", "en": "Start move"},
  pickError: {"zh": "无法选择目录", "en": "Could not select the folder"},
  checking: {"zh": "正在检查路径", "en": "Checking paths"},
  checkError: {"zh": "路径检查失败", "en": "Path check failed"},
  preparing: {"zh": "正在准备迁移", "en": "Preparing to move"},
  keepOpen: {"zh": "迁移完成前，请保持 SuperLink 窗口打开。", "en": "Keep SuperLink open until the move finishes."},
  canceled: {"zh": "迁移已取消", "en": "Move canceled"},
  unchanged: {"zh": "原目录可以继续使用。", "en": "You can still use the original folder."},
  success: {"zh": "迁移完成", "en": "Move complete"},
  linked: {"zh": "现在可以通过原路径访问目标目录中的文件。", "en": "You can access your files at the original path."},
  failed: {"zh": "迁移未能完成全部步骤", "en": "Some steps could not be completed"},
  canceling: {"zh": "正在取消迁移", "en": "Canceling the move"},
  discard: {"zh": "正在清理临时副本。", "en": "Removing the temporary copy."},
  finishing: {"zh": "正在完成迁移", "en": "Finishing the move"},
  copied: {"zh": "复制阶段已结束，请保持此窗口打开。", "en": "Copying has finished. Keep this window open."},
  cancelError: {"zh": "无法发送取消请求", "en": "Could not request cancellation"},
  connection: {"zh": "无法连接 SuperLink", "en": "Could not connect to SuperLink"},
  desktop: {"zh": "请在 SuperLink 桌面程序中打开此界面。", "en": "Open this page in the SuperLink desktop app."},
  startup: {"zh": "无法启动 SuperLink", "en": "Could not start SuperLink"},
  moving: {"zh": "正在迁移", "en": "Moving folder"},
  oneSource: {"zh": "请选择一个源目录", "en": "Choose one source folder"},
  oneFolder: {"zh": "一次只能迁移一个文件夹。", "en": "You can move only one folder at a time."},
  settings: {"zh": "设置", "en": "Settings"},
  theme: {"zh": "外观", "en": "Appearance"},
  language: {"zh": "语言", "en": "Language"},
  system: {"zh": "跟随系统", "en": "System default"},
  light: {"zh": "浅色", "en": "Light"},
  dark: {"zh": "深色", "en": "Dark"},
  done: {"zh": "完成", "en": "Done"},
};

const theme = document.querySelector("#theme");
const locale = document.querySelector("#language");
const dark = matchMedia("(prefers-color-scheme: dark)");
let systemLanguage = "";
let currentLanguage;

export function language() {
  return currentLanguage;
}

export function t(key) {
  return messages[key][currentLanguage];
}

// Keep paths, recovery instructions and native diagnostics intact.
const errors = {
  "source path too long": "源路径过长",
  "destination path too long": "目标路径过长",
  "temporary copy path too long": "临时副本路径过长",
  "backup path too long": "备份路径过长",
  "junction target path too long": "目录联接目标路径过长",
  "path component too long": "单个文件或文件夹名称过长",
  "Unknown folder type": "未知的目录类型",
  "Cannot check paths right now": "当前无法检查迁移路径",
  "Choose a full local path with a drive letter, e.g.": "请选择带盘符的完整本地路径，例如",
  "Cannot start a move right now": "当前无法开始迁移",
  "The preview expired. Check the paths again.": "路径预览已失效，请重新检查",
  "destination already exists": "目标目录已存在",
  "destination is inside the source directory": "目标路径位于源目录中",
  "source is a hidden or system folder": "源目录是隐藏目录或系统目录",
  "choose a data folder on a local drive": "请选择本地磁盘上的数据目录",
  "choose a destination folder on a local drive": "请选择本地磁盘上的目标目录",
  "check source path": "检查源路径",
  "check destination path": "检查目标路径",
  "check source": "检查源目录",
  "check destination": "检查目标目录",
  "reparse points are unsupported": "不支持重解析点",
  "expected a directory": "请选择目录",
  "copy source": "复制源目录",
  "original path restored": "原路径已恢复",
};

export function translateError(message) {
  if (currentLanguage !== "zh") return message;
  for (const [prefix, translation] of Object.entries(errors)) {
    if (message === prefix || message.startsWith(prefix + ":") || message.startsWith(prefix + " ")) {
      const detail = message.slice(prefix.length);
      if (prefix.endsWith("too long")) {
        return translation + detail.replace(" UTF-16 units):", " 个 UTF-16 代码单元)：").replace("\nSource: ", "\n源路径：");
      }
      return translation + detail;
    }
  }
  return message;
}

function applyTheme() {
  const mode = theme.value;
  document.documentElement.dataset.theme = mode === "system" ? (dark.matches ? "dark" : "light") : mode;
  const method = {system: "WindowSetSystemDefaultTheme", dark: "WindowSetDarkTheme", light: "WindowSetLightTheme"};
  window.runtime?.[method[mode]]?.();
}

function bindSetting(select, apply) {
  const key = "superlink." + select.id;
  try {
    const value = localStorage.getItem(key);
    if ([...select.options].some(option => option.value === value)) select.value = value;
  } catch {
    // WebView storage may be disabled. Preferences still work for this session.
  }
  select.addEventListener("change", () => {
    apply();
    try {
      localStorage.setItem(key, select.value);
    } catch {
      // Continue using the in-memory setting.
    }
  });
  apply();
}

export function initPreferences(onLanguageChange) {
  const button = document.querySelector("#preferences");
  button.onclick = () => document.querySelector("#settings").showModal();

  function applyLanguage() {
    const fallback = /^zh\b/i.test(systemLanguage || navigator.language) ? "zh" : "en";
    const next = locale.value === "system" ? fallback : locale.value;
    if (currentLanguage === next) return;
    currentLanguage = next;
    document.documentElement.lang = next === "zh" ? "zh-CN" : "en";
    for (const node of document.querySelectorAll("[data-text]")) node.textContent = t(node.dataset.text);
    for (const node of document.querySelectorAll("[data-placeholder]")) node.placeholder = t(node.dataset.placeholder);
    for (const node of document.querySelectorAll("[data-aria-label]")) {
      node.setAttribute("aria-label", t(node.dataset.ariaLabel));
    }
    button.title = t("settings");
    onLanguageChange();
  }

  async function refreshLanguage() {
    try {
      systemLanguage = await window.go?.main?.App?.SystemLanguage?.();
    } catch {
      systemLanguage = "";
    }
    applyLanguage();
  }

  bindSetting(theme, applyTheme);
  bindSetting(locale, applyLanguage);
  dark.addEventListener("change", () => {
    if (theme.value === "system") applyTheme();
  });
  window.addEventListener("languagechange", refreshLanguage);
  window.addEventListener("focus", refreshLanguage);
  refreshLanguage();
}
