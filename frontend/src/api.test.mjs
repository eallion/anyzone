import test from "node:test";
import assert from "node:assert/strict";
import { File } from "node:buffer";

let importCounter = 0;
async function loadApi() {
  importCounter += 1;
  return import(`./api.js?test=${importCounter}`);
}

function installGlobals(overrides) {
  const saved = [];
  for (const [key, value] of Object.entries(overrides)) {
    saved.push([key, Object.getOwnPropertyDescriptor(globalThis, key)]);
    Object.defineProperty(globalThis, key, {
      value,
      writable: true,
      configurable: true,
    });
  }
  return () => {
    for (const [key, descriptor] of saved.reverse()) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor);
      else delete globalThis[key];
    }
  };
}

function patchMethod(target, key, value) {
  const descriptor = Object.getOwnPropertyDescriptor(target, key);
  Object.defineProperty(target, key, { value, writable: true, configurable: true });
  return () => {
    if (descriptor) Object.defineProperty(target, key, descriptor);
    else delete target[key];
  };
}

function makeFakeInput() {
  const listeners = new Map();
  const input = {
    type: "",
    accept: "",
    style: {},
    files: null,
    removed: false,
    appendedBeforeClick: false,
    addEventListener(type, fn) {
      listeners.set(type, fn);
    },
    removeEventListener(type, fn) {
      if (listeners.get(type) === fn) listeners.delete(type);
    },
    click() {
      input.appendedBeforeClick = input.inDom === true;
      const behavior = input._behavior;
      if (behavior === "file") {
        input.files = [input._file];
        listeners.get("change")?.({ target: input });
      } else if (behavior === "cancel") {
        listeners.get("cancel")?.({ target: input });
      } else if (behavior === "no-file") {
        input.files = [];
        listeners.get("change")?.({ target: input });
      }
    },
    remove() {
      input.removed = true;
      if (input._onRemove) input._onRemove();
    },
  };
  return input;
}

test("httpCall uses RPC endpoint, JSON args, custom header and error extraction", async () => {
  const requests = [];
  let responseBody = { result: [{ id: "acc-1" }] };
  let responseStatus = 200;
  const restore = installGlobals({
    window: {},
    fetch: async (url, options) => {
      requests.push({ url, options });
      return new Response(JSON.stringify(responseBody), {
        status: responseStatus,
        headers: { "Content-Type": "application/json" },
      });
    },
  });
  try {
    const { api } = await loadApi();
    const result = await api.listAccounts();
    assert.deepEqual(result, [{ id: "acc-1" }]);
    assert.equal(requests.length, 1);
    assert.equal(requests[0].url, "/api/rpc/ListAccounts");
    assert.equal(requests[0].options.method, "POST");
    assert.equal(requests[0].options.headers["Content-Type"], "application/json");
    assert.equal(requests[0].options.headers["X-AnyZone-Request"], "1");
    assert.deepEqual(JSON.parse(requests[0].options.body), { args: [] });

    responseStatus = 400;
    responseBody = { error: "参数错误" };
    await assert.rejects(
      () => api.listAccounts(),
      (err) => err instanceof Error && err.message === "参数错误"
    );
  } finally {
    restore();
  }
});

test("401 triggers session expiry handler only for protected calls and export", async () => {
  let handlerCalls = 0;
  const requests = [];
  const restore = installGlobals({
    window: {},
    fetch: async (url, options) => {
      requests.push({ url, options });
      if (url === "/api/rpc/Lock") {
        return new Response(JSON.stringify({ result: null }), { status: 200 });
      }
      if (url === "/api/config/export") {
        return new Response(JSON.stringify({ error: "会话失效" }), { status: 401 });
      }
      return new Response(JSON.stringify({ error: "会话失效或 PIN 错误" }), { status: 401 });
    },
  });
  try {
    const { api, setSessionExpiredHandler } = await loadApi();
    setSessionExpiredHandler(() => {
      handlerCalls += 1;
    });

    await assert.rejects(() => api.listAccounts(), /会话失效或 PIN 错误/);
    assert.equal(handlerCalls, 1);

    // VerifyPin and SetupPin failures must not call the expiry handler.
    await assert.rejects(() => api.verifyPin("0000"), /会话失效或 PIN 错误/);
    await assert.rejects(() => api.setupPin("0000"), /会话失效或 PIN 错误/);
    assert.equal(handlerCalls, 1);

    // Lock must not trigger the expiry handler.
    await api.lock();
    assert.equal(handlerCalls, 1);

    // Config export 401 is protected and must trigger the handler once.
    await assert.rejects(() => api.exportConfig(), /会话失效/);
    assert.equal(handlerCalls, 2);

    // Unregistering clears the handler.
    setSessionExpiredHandler(null);
    await assert.rejects(() => api.listAccounts(), /会话失效或 PIN 错误/);
    assert.equal(handlerCalls, 2);
  } finally {
    restore();
  }
});

test("exportConfig downloads backup blob and returns filename", async () => {
  const appended = [];
  let clicked = false;
  let removed = false;
  const revoked = [];
  const fakeAnchor = {
    href: "",
    download: "",
    style: {},
    click() {
      clicked = true;
    },
    remove() {
      removed = true;
    },
  };
  const restoreGlobals = installGlobals({
    window: {},
    document: {
      createElement(tag) {
        assert.equal(tag, "a");
        return fakeAnchor;
      },
      body: {
        appendChild(node) {
          assert.equal(node, fakeAnchor);
          appended.push(node);
        },
      },
    },
    fetch: async (url, options) => {
      assert.equal(url, "/api/config/export");
      assert.equal(options.method, "POST");
      assert.equal(options.headers["X-AnyZone-Request"], "1");
      return new Response(JSON.stringify({ settings: {}, accounts: [] }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    },
  });
  const restoreCreate = patchMethod(URL, "createObjectURL", () => "blob:anyzone-backup");
  const restoreRevoke = patchMethod(URL, "revokeObjectURL", (url) => {
    revoked.push(url);
  });
  try {
    const { api } = await loadApi();
    const filename = await api.exportConfig();
    assert.equal(filename, "anyzone-backup.json");
    assert.equal(appended.length, 1);
    assert.equal(fakeAnchor.href, "blob:anyzone-backup");
    assert.equal(fakeAnchor.download, "anyzone-backup.json");
    assert.equal(clicked, true);
    assert.equal(removed, true);
    await new Promise((resolve) => setTimeout(resolve, 5));
    assert.deepEqual(revoked, ["blob:anyzone-backup"]);
  } finally {
    restoreCreate();
    restoreRevoke();
    restoreGlobals();
  }
});

test("importConfig uploads selected file, handles cancel and clears DOM node", async () => {
  let mode = "file";
  let selectedFile = new File(['{"settings":{},"accounts":[]}'], "backup.json", { type: "application/json" });
  const inputs = [];
  let appendedCount = 0;
  let fetchCalls = 0;
  let lastRequest = null;
  let responseStatus = 200;
  let responseBody = { filename: "restored-from-server.json" };
  const restoreGlobals = installGlobals({
    window: {},
    document: {
      createElement(tag) {
        assert.equal(tag, "input");
        const input = makeFakeInput();
        input._behavior = mode;
        input._file = selectedFile;
        input._onRemove = () => {
          input.inDom = false;
        };
        inputs.push(input);
        return input;
      },
      body: {
        appendChild(node) {
          appendedCount += 1;
          assert.equal(node.removed, false);
          node.inDom = true;
        },
      },
    },
    fetch: async (url, options) => {
      fetchCalls += 1;
      lastRequest = { url, options };
      return new Response(JSON.stringify(responseBody), {
        status: responseStatus,
        headers: { "Content-Type": "application/json" },
      });
    },
  });
  try {
    const { api, setSessionExpiredHandler } = await loadApi();

    const filename = await api.importConfig();
    assert.equal(filename, "restored-from-server.json");
    assert.equal(appendedCount, 1);
    assert.equal(inputs[0].type, "file");
    assert.equal(inputs[0].accept, ".json,application/json");
    assert.equal(inputs[0].appendedBeforeClick, true);
    assert.equal(inputs[0].removed, true);
    assert.equal(fetchCalls, 1);
    assert.equal(lastRequest.url, "/api/config/import");
    assert.equal(lastRequest.options.method, "POST");
    assert.equal(lastRequest.options.headers["X-AnyZone-Request"], "1");
    assert.ok(lastRequest.options.body instanceof FormData);
    const uploaded = lastRequest.options.body.get("file");
    assert.equal(uploaded.name, "backup.json");
    assert.equal(await uploaded.text(), '{"settings":{},"accounts":[]}');
    const headerNames = Object.keys(lastRequest.options.headers).map((key) => key.toLowerCase());
    assert.equal(headerNames.includes("content-type"), false);

    // Cancel returns an empty string without uploading, and removes the node.
    mode = "cancel";
    const cancelResult = await api.importConfig();
    assert.equal(cancelResult, "");
    assert.equal(fetchCalls, 1);
    assert.equal(inputs[1].appendedBeforeClick, true);
    assert.equal(inputs[1].removed, true);

    // No file selected behaves like cancel.
    mode = "no-file";
    const emptyResult = await api.importConfig();
    assert.equal(emptyResult, "");
    assert.equal(fetchCalls, 1);
    assert.equal(inputs[2].removed, true);

    // 401 during import triggers the session expiry handler and rejects.
    mode = "file";
    responseStatus = 401;
    responseBody = { error: "会话失效" };
    let handlerCalls = 0;
    setSessionExpiredHandler(() => {
      handlerCalls += 1;
    });
    await assert.rejects(() => api.importConfig(), /会话失效/);
    assert.equal(handlerCalls, 1);
    assert.equal(inputs[3].removed, true);
  } finally {
    restoreGlobals();
  }
});
