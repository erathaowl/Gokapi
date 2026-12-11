const test = require("node:test");
const assert = require("node:assert/strict");
global.File = require("node:buffer").File;
const { clipboardTextToFile, clipboardBlobToFile, getPastedFiles, readClipboardFiles, isRegularPasteTarget } =
    require("../internal/webserver/web/static/js/all_public.js");

function nativeClipboard({ files = [], items = [], text = "", uri = "" } = {}) {
    return { files, items, getData: type => type === "text/plain" ? text : type === "text/uri-list" ? uri : "" };
}

function item(types) {
    return {
        types: Object.keys(types),
        getType: async type => {
            if (types[type] instanceof Error) throw types[type];
            return types[type];
        }
    };
}

test("plain text, URLs, Unicode and line breaks are preserved exactly", async () => {
    const text = "  caffè 🌍\nsecond line\r\n";
    const file = clipboardTextToFile(text);
    assert.equal(file.name, "pasted-text.txt");
    assert.equal(file.type, "text/plain");
    assert.equal(await file.text(), text);
    assert.equal(clipboardTextToFile("https://example.test/").name, "pasted-link.txt");
    assert.equal(clipboardTextToFile(""), null);
    assert.equal(await clipboardTextToFile(" ").text(), " ");
});

test("native paste preserves multiple files and skips duplicate text and file representations", () => {
    const files = [new File(["abc"], "a.pdf", { type: "application/pdf" }), new File(["def"], "b.zip")];
    const items = [{ kind: "file", getAsFile: () => files[0] }];
    assert.deepEqual(getPastedFiles(nativeClipboard({ files, items, text: "metadata" })), files);
    assert.deepEqual(getPastedFiles(nativeClipboard({ items })), [files[0]]);
    assert.deepEqual(getPastedFiles(nativeClipboard({ items: [{ kind: "file", getAsFile: () => null }] })), []);
});

test("native text and URI-list fallback ignore HTML metadata", async () => {
    const items = [{ kind: "string", type: "text/html" }];
    assert.equal(await getPastedFiles(nativeClipboard({ items, text: "real text" }))[0].text(), "real text");
    assert.equal(await getPastedFiles(nativeClipboard({ uri: "https://example.test" }))[0].text(), "https://example.test");
    assert.deepEqual(getPastedFiles(nativeClipboard({ items })), []);
    assert.deepEqual(getPastedFiles(null), []);
});

test("binary blobs have safe generated names and preserve their bytes", async () => {
    const blob = new Blob([Uint8Array.of(0, 127, 255)], { type: "image/png" });
    const file = clipboardBlobToFile(blob);
    assert.equal(file.name, "pasted-image.png");
    assert.equal(file.type, "image/png");
    assert.deepEqual([...new Uint8Array(await file.arrayBuffer())], [0, 127, 255]);
    assert.equal(clipboardBlobToFile(new Blob(["x"]), "application/pdf").name, "pasted-file.pdf");
    assert.equal(clipboardBlobToFile(new Blob(["x"])).name, "pasted-file.bin");
    const original = new File(["x"], "original.pdf", { type: "application/pdf" });
    assert.equal(clipboardBlobToFile(original), original);
});

test("async clipboard chooses one representation per item and supports multiple items", async () => {
    const png = new Blob(["png"], { type: "image/png" });
    const plain = new Blob(["text"], { type: "text/plain" });
    const files = await readClipboardFiles({ read: async () => [
        item({ "text/plain": plain, "text/html": new Blob(["<img>"]), "image/png": png }),
        item({ "application/pdf": new Blob(["pdf"], { type: "application/pdf" }) }),
        item({ "text/plain": plain, "text/html": new Blob(["<b>text</b>"]) }),
        item({ "text/html": new Blob(["<img>"]) })
    ] });
    assert.deepEqual(files.map(file => file.name), ["pasted-image.png", "pasted-file.pdf", "pasted-text.txt"]);
    assert.deepEqual(await Promise.all(files.map(file => file.text())), ["png", "pdf", "text"]);
});

test("async clipboard supports text-only browsers, empty and denied access", async () => {
    assert.equal(await (await readClipboardFiles({ readText: async () => "hello" }))[0].text(), "hello");
    assert.deepEqual(await readClipboardFiles(undefined), []);
    assert.deepEqual(await readClipboardFiles({ readText: async () => "" }), []);
    assert.deepEqual(await readClipboardFiles({ read: async () => [] }), []);
    await assert.rejects(readClipboardFiles({ read: async () => { throw new Error("NotAllowedError"); } }), /NotAllowedError/);
});

test("async clipboard tries another representation if a binary read fails", async () => {
    const files = await readClipboardFiles({ read: async () => [
        item({ "image/png": new Error("unavailable"), "text/plain": new Blob(["fallback"]) })
    ] });
    assert.equal(await files[0].text(), "fallback");
});

test("regular input and editable fields are excluded from global paste", () => {
    assert.equal(isRegularPasteTarget(null), false);
    assert.equal(isRegularPasteTarget({}), false);
    assert.equal(isRegularPasteTarget({ isContentEditable: true }), true);
    assert.equal(isRegularPasteTarget({ closest: () => ({}) }), true);
    assert.equal(isRegularPasteTarget({ closest: () => null }), false);
});
