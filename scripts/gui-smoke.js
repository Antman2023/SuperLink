async ({ source, destinationRoot, destination }) => {
  const select = (id) => document.getElementById(id);
  const primary = select("primary");
  const confirmation = select("confirm");
  const stages = [];

  function assert(condition, message) {
    if (!condition) throw new Error(message);
  }

  async function waitFor(check, message) {
    const deadline = Date.now() + 8000;
    while (Date.now() < deadline) {
      if (check()) return;
      await new Promise((resolve) => setTimeout(resolve, 30));
    }
    throw new Error(message);
  }

  let failure = "";
  try {
    await waitFor(() => !select("source").disabled, "The desktop UI failed to initialise");
    assert(select("source").value === source, "The launch argument did not populate the source");
    const targetField = select("destination");
    targetField.value = destinationRoot;
    targetField.dispatchEvent(new Event("input"));
    let filesCopied;
    window.runtime.EventsOn("superlink:progress", (update) => {
      if (stages.at(-1) !== update.stage) stages.push(update.stage);
      filesCopied = update.filesCopied;
    });
    primary.click();

    await waitFor(() => primary.textContent === "开始迁移", "The migration preview did not complete");
    assert(select("preview").textContent === destination, "The generated destination is incorrect");
    primary.click();
    assert(confirmation.open, "The confirmation dialog did not open");
    assert(select("confirm-destination").textContent === destination, "The confirmation displayed a different destination");
    confirmation.querySelector("[value=cancel]").click();
    await waitFor(() => !confirmation.open, "The confirmation dialog did not close");
    await window.go.main.DesktopSmoke.CheckCancellation();

    primary.click();
    confirmation.querySelector("[value=migrate]").click();
    await waitFor(() => filesCopied === 1 && !select("cancel-migration").hidden, "The copy progress did not update");
    assert(select("status-detail").textContent.includes("1 个文件"), "The copied file count was not shown");
    select("cancel-migration").click();
    await waitFor(() => select("status-title").textContent === "正在取消迁移", "The cancellation request was not accepted");
    await window.go.main.DesktopSmoke.ResumeCopy();
    await waitFor(() => select("status-title").textContent === "迁移已取消", "Copy cancellation did not finish");
    await window.go.main.DesktopSmoke.CheckCancellation();

    stages.length = 0;
    primary.click();
    await waitFor(() => primary.textContent === "开始迁移", "The preview could not be retried after cancellation");
    primary.click();
    confirmation.querySelector("[value=migrate]").click();
    await waitFor(() => ["success", "error"].includes(select("status").dataset.tone), "The migration did not finish");
    assert(select("status").dataset.tone === "success", select("status-detail").textContent);
    await waitFor(() => stages.includes("cleaning"), "The cleanup progress event was not received");
    assert(stages.join(",") === "copying,switching,cleaning", "The migration progress events are incorrect");
    assert(filesCopied === 1, "The migration progress did not report the copied file");
  } catch (error) {
    failure = String(error);
  }

  await window.go.main.DesktopSmoke.Finish(failure);
}
