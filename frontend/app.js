import { initPreferences, t, language, translateError } from "./preferences.js";

const form = document.querySelector("#setup");
const actions = document.querySelector(".actions");
const source = document.querySelector("#source");
const destination = document.querySelector("#destination");
const primary = document.querySelector("#primary");
const pickers = [...document.querySelectorAll("[data-picker]")];
const preview = document.querySelector("#preview");
const status = document.querySelector("#status");
const statusTitle = document.querySelector("#status-title");
const statusDetail = document.querySelector("#status-detail");
const progressBar = document.querySelector("#progress");
const cancelButton = document.querySelector("#cancel-migration");
const backup = document.querySelector("#backup");
const backupPath = document.querySelector("#backup-path");
const confirm = document.querySelector("#confirm");

let currentStatus;
let ready = false;
let operation = "initializing";
let plan = null;
let lastDestination = "";
let complete = false;
let activeMigration = null;

function render() {
  const locked = !ready || operation !== "";
  actions.hidden = operation === "migrating";
  for (const field of [source, destination, ...pickers]) {
    field.disabled = locked;
  }
  primary.disabled = locked || (!complete && (!source.value.trim() || !destination.value.trim()));
  primary.textContent = t(complete ? "another" : plan ? "start" : "check");

  const output = plan?.destination || lastDestination;
  preview.textContent = output || t("empty");
  preview.toggleAttribute("data-ready", Boolean(output));
}

function showStatus(tone, title, detail = "", path = "") {
  currentStatus = { title, detail };
  translateStatus();
  status.hidden = !title;
  status.dataset.tone = tone;
  statusDetail.hidden = !detail;
  progressBar.hidden = tone !== "progress";
  cancelButton.hidden = tone !== "progress" || activeMigration?.stage !== "copying";
  cancelButton.disabled = Boolean(activeMigration?.cancelling);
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
  return { error: error instanceof Error ? error.message : String(error) };
}

async function chooseFolder(button, api) {
  const kind = button.dataset.picker;
  const field = kind === "source" ? source : destination;
  operation = "picking";
  render();
  try {
    const path = await api.ChooseFolder(kind, field.value.trim(), language());
    if (path) {
      field.value = path;
      resetPreview();
    }
  } catch (error) {
    showStatus("error", "pickError", errorMessage(error));
  } finally {
    operation = "";
    render();
    button.focus();
  }
}

async function checkPaths(api) {
  operation = "checking";
  showStatus("progress", "checking");
  render();
  try {
    plan = await api.Preview(source.value.trim(), destination.value.trim());
    lastDestination = "";
    showStatus("", "");
  } catch (error) {
    lastDestination = "";
    showStatus("error", "checkError", errorMessage(error));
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
  activeMigration = { id: selected.id, stage: "", cancelling: false };
  operation = "migrating";
  showStatus("progress", "preparing", "keepOpen");
  render();

  try {
    const result = await api.Migrate(selected.id);
    if (result.canceled) {
      showStatus("info", "canceled", "unchanged");
    } else {
      complete = true;
      showStatus("success", "success", "linked");
    }
  } catch (error) {
    showStatus("error", "failed", errorMessage(error));
  } finally {
    activeMigration = null;
    operation = "";
    render();
    primary.focus();
  }
}

async function cancelMigration(api) {
  const current = activeMigration;
  if (current?.stage !== "copying" || current.cancelling) return;

  current.cancelling = true;
  cancelButton.disabled = true;
  try {
    const accepted = await api.CancelMigration(current.id);
    if (activeMigration !== current || current.stage !== "copying") return;
    if (accepted) {
      showStatus("progress", "canceling", "discard");
    } else {
      current.stage = "";
      showStatus("progress", "finishing", "copied");
    }
  } catch (error) {
    if (activeMigration !== current || current.stage !== "copying") return;
    current.cancelling = false;
    showStatus("progress", "cancelError", errorMessage(error));
  }
}

function formatCopiedBytes(bytes) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit++;
  }
  return bytes.toLocaleString(language(), { maximumFractionDigits: 1 }) + " " + units[unit];
}

function translateStatus() {
  if (!currentStatus) return;
  const { title, detail } = currentStatus;
  statusTitle.textContent = title ? t(title) : "";
  if (typeof detail === "string") {
    statusDetail.textContent = detail ? t(detail) : "";
  } else if ("error" in detail) {
    statusDetail.textContent = translateError(detail.error);
  } else {
    const count = detail.filesCopied.toLocaleString(language());
    const size = formatCopiedBytes(detail.bytesCopied);
    statusDetail.textContent = language() === "zh"
      ? `已复制 ${count} 个文件（${size}）。请保持此窗口打开。`
      : `Copied ${count} ${detail.filesCopied === 1 ? "file" : "files"} (${size}). Keep this window open.`;
  }
}

async function initialize() {
  initPreferences(() => {
    render();
    translateStatus();
  });
  const api = window.go?.main?.App;
  const runtime = window.runtime;
  if (!api || !runtime) {
    showStatus("error", "connection", "desktop");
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
    showStatus("error", "startup", errorMessage(error));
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

  cancelButton.addEventListener("click", () => cancelMigration(api));

  runtime.EventsOn("superlink:progress", (update) => {
    if (!activeMigration || (activeMigration.cancelling && update.stage === "copying")) return;
    activeMigration.stage = update.stage;
    const stage = ["copying", "switching", "cleaning"].includes(update.stage) ? update.stage : "moving";
    showStatus("progress", stage, update, update.backup);
  });

  runtime.OnFileDrop((_x, _y, paths) => {
    if (operation || document.querySelector("dialog[open]")) return;
    if (paths.length !== 1) {
      showStatus("error", "oneSource", "oneFolder");
      return;
    }
    source.value = paths[0];
    resetPreview();
    source.focus();
  });

  source.focus();
}

window.addEventListener("DOMContentLoaded", initialize);
