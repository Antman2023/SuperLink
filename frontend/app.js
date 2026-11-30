const form = document.querySelector("#setup");
const source = document.querySelector("#source");
const destination = document.querySelector("#destination");
const primary = document.querySelector("#primary");
const pickers = [...document.querySelectorAll("[data-picker]")];
const preview = document.querySelector("#preview");
const status = document.querySelector("#status");
const statusTitle = document.querySelector("#status-title");
const statusDetail = document.querySelector("#status-detail");
const progressBar = document.querySelector("#progress");
const backup = document.querySelector("#backup");
const backupPath = document.querySelector("#backup-path");
const confirm = document.querySelector("#confirm");

const stageTitles = {
  copying: "正在复制源目录",
  switching: "正在复查源目录并创建目录联接",
  cleaning: "正在清理临时备份",
};

let ready = false;
let operation = "initializing";
let plan = null;
let lastDestination = "";
let complete = false;
let temporaryBackup = "";

function render() {
  const locked = !ready || operation !== "";
  for (const field of [source, destination, ...pickers]) {
    field.disabled = locked;
  }
  primary.disabled = locked || (!complete && (!source.value.trim() || !destination.value.trim()));
  primary.textContent = complete ? "迁移其他目录" : plan ? "开始迁移" : "检查路径";

  const output = plan?.destination || lastDestination;
  preview.textContent = output || "检查路径后显示";
  preview.toggleAttribute("data-ready", Boolean(output));
}

function showStatus(tone, title, detail = "", path = "") {
  status.hidden = !title;
  status.dataset.tone = tone;
  statusTitle.textContent = title;
  statusDetail.hidden = !detail;
  statusDetail.textContent = detail;
  progressBar.hidden = tone !== "progress";
  backup.hidden = !path;
  backupPath.textContent = path;
}

function resetPreview() {
  plan = null;
  lastDestination = "";
  complete = false;
  showStatus("", "");
  render();
}

function errorMessage(error) {
  return error instanceof Error ? error.message : String(error);
}

async function chooseFolder(button, api) {
  const kind = button.dataset.picker;
  const field = kind === "source" ? source : destination;
  operation = "picking";
  render();
  try {
    const path = await api.ChooseFolder(kind, field.value.trim());
    if (path) {
      field.value = path;
      resetPreview();
    }
  } catch (error) {
    showStatus("error", "无法选择目录", errorMessage(error));
  } finally {
    operation = "";
    render();
    button.focus();
  }
}

async function checkPaths(api) {
  operation = "checking";
  showStatus("progress", "正在检查路径");
  render();
  try {
    plan = await api.Preview(source.value.trim(), destination.value.trim());
    lastDestination = "";
    showStatus("", "");
  } catch (error) {
    lastDestination = "";
    showStatus("error", "路径检查失败", errorMessage(error));
  } finally {
    operation = "";
    render();
    primary.focus();
  }
}

async function migrate(api) {
  if (!plan || operation) return;

  const selected = plan;
  lastDestination = selected.destination;
  plan = null;
  temporaryBackup = "";
  operation = "migrating";
  showStatus("progress", "正在准备迁移", "迁移完成前，请保持 SuperLink 窗口打开。");
  render();

  try {
    await api.Migrate(selected.id);
    complete = true;
    showStatus("success", "迁移完成", "现在可以通过原路径访问目标目录中的文件。");
  } catch (error) {
    showStatus("error", "迁移未能完成全部步骤", errorMessage(error));
  } finally {
    operation = "";
    render();
    primary.focus();
  }
}

async function initialize() {
  const api = window.go?.main?.App;
  const runtime = window.runtime;
  if (!api || !runtime) {
    showStatus("error", "无法连接 SuperLink", "请在 SuperLink 桌面程序中打开此界面。");
    return;
  }

  try {
    const settings = await api.Settings();
    source.value = settings.source;
    destination.value = settings.destinationRoot;
    const version = document.querySelector("#version");
    version.textContent = settings.version;
    version.hidden = !settings.version;
    ready = true;
  } catch (error) {
    showStatus("error", "无法启动 SuperLink", errorMessage(error));
    return;
  } finally {
    operation = "";
    render();
  }

  for (const field of [source, destination]) {
    field.addEventListener("input", resetPreview);
  }
  for (const button of pickers) {
    button.addEventListener("click", () => chooseFolder(button, api));
  }

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (primary.disabled) return;

    if (complete) {
      source.value = "";
      resetPreview();
      source.focus();
    } else if (plan) {
      document.querySelector("#confirm-source").textContent = plan.source;
      document.querySelector("#confirm-destination").textContent = plan.destination;
      confirm.returnValue = "";
      confirm.showModal();
    } else {
      checkPaths(api);
    }
  });

  confirm.addEventListener("close", () => {
    if (confirm.returnValue === "migrate") migrate(api);
    else primary.focus();
  });

  runtime.EventsOn("superlink:progress", (update) => {
    if (operation !== "migrating") return;
    temporaryBackup = update.backup || temporaryBackup;
    showStatus("progress", stageTitles[update.stage] || "正在迁移", "请保持此窗口打开。", temporaryBackup);
  });

  runtime.OnFileDrop((_x, _y, paths) => {
    if (operation || confirm.open) return;
    if (paths.length !== 1) {
      showStatus("error", "请选择一个源目录", "一次只能迁移一个文件夹。");
      return;
    }
    source.value = paths[0];
    resetPreview();
    source.focus();
  });

  source.focus();
}

window.addEventListener("DOMContentLoaded", initialize);
