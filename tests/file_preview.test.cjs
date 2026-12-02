const test = require("node:test");
const assert = require("node:assert/strict");
const { previewType, readPreview, renderMarkdown } = require("../internal/webserver/web/static/js/file_preview.js");

test("selects only supported preview formats and keeps active documents inert", () => {
    const cases = [
        ["photo.JPG", "", "image"],
        ["report.pdf", "", "pdf"],
        ["song.mp3", "", "audio"],
        ["movie.webm", "", "video"],
        ["notes.txt", "", "text"],
        ["README.md", "application/octet-stream", "markdown"],
        ["README", "text/markdown", "markdown"],
        ["data", "application/json", "text"],
        ["page.html", "text/html", "text"],
        ["picture.svg", "image/svg+xml", "text"],
        ["archive.zip", "application/zip", null]
    ];
    for (const [filename, mime, kind] of cases) {
        assert.equal(previewType(filename, mime)?.kind ?? null, kind);
    }
    assert.equal(previewType("note.txt", "").maxBytes, 1024 * 1024);
    assert.equal(previewType("movie.mp4", "").maxBytes, 128 * 1024 * 1024);
});

const url = new URL("https://example.test/downloadFile?id=abc");
function downloadResponse(body, { status = 200, finalUrl = url.href, attachment = true, redirected = false } = {}) {
    const response = new Response(body, {
        status,
        headers: attachment ? { "Content-Disposition": "attachment; filename=test.txt" } : {}
    });
    Object.defineProperty(response, "url", { value: finalUrl });
    Object.defineProperty(response, "redirected", { value: redirected });
    return response;
}

test("reads exact file bytes for preview and saving", async () => {
    const type = previewType("test.txt", "");
    const blob = await readPreview(downloadResponse("hello"), url, 5, type);
    assert.equal(await blob.text(), "hello");
    assert.equal(blob.type, "text/plain");
});

test("rejects authentication pages, error responses, and size mismatches", async () => {
    const type = previewType("test.txt", "");
    await assert.rejects(readPreview(downloadResponse("login", {
        finalUrl: "https://example.test/d?id=abc", attachment: false, redirected: true
    }), url, 5, type));
    await assert.rejects(readPreview(downloadResponse("error", { status: 403 }), url, 5, type));
    await assert.rejects(readPreview(downloadResponse("error", { attachment: false }), url, 5, type));
    await assert.rejects(readPreview(downloadResponse("too long"), url, 5, type));
    await assert.rejects(readPreview(downloadResponse("short"), url, 6, type));
    await assert.rejects(readPreview(downloadResponse("abc"), url, type.maxBytes + 1, type));
});

test("accepts a successful redirected object-storage download", async () => {
    const type = previewType("test.txt", "");
    const response = downloadResponse("hello", {
        finalUrl: "https://storage.example.test/object", attachment: false, redirected: true
    });
    assert.equal(await (await readPreview(response, url, 5, type)).text(), "hello");
});

test("Markdown creates safe nodes and does not render active content or remote images", () => {
    class Node {
        constructor(tag) {
            this.tag = tag;
            this.children = [];
            this.style = {};
        }
        append(...nodes) { this.children.push(...nodes); }
    }

    global.document = {
        createElement: tag => new Node(tag),
        createTextNode: text => ({ tag: "#text", textContent: text })
    };

    try {
        const root = new Node("div");
        renderMarkdown([
            "# Title", "", "**bold** and *italic*", "",
            "- first", "- second", "",
            "| a | b |", "| --- | --- |", "| 1 | 2 |", "",
            "<script>alert(1)</script>", "",
            "![external](https://example.test/image.png)", "",
            "[bad](javascript:alert)", "",
            "[good](https://example.test/)"
        ].join("\n"), root);
        const descendants = node => [node, ...(node.children || []).flatMap(descendants)];
        const nodes = descendants(root);
        for (const tag of ["h1", "strong", "em", "ul", "li", "table", "th", "td"]) {
            assert.ok(nodes.some(node => node.tag === tag), tag);
        }
        assert.ok(!nodes.some(node => node.tag === "script" || node.tag === "img"));
        assert.ok(nodes.some(node => node.textContent?.includes("<script>")));
        assert.deepEqual(nodes.filter(node => node.tag === "a").map(node => node.href), ["https://example.test/"]);
    } finally {
        delete global.document;
    }
});
