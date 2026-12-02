(() => {
    "use strict";

    const textLimit = 1024 * 1024;
    const mediaLimit = 128 * 1024 * 1024;

    const formats = new Map(Object.entries({
        jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", gif: "image/gif",
        webp: "image/webp", avif: "image/avif", bmp: "image/bmp", ico: "image/x-icon",
        tif: "image/tiff", tiff: "image/tiff", heic: "image/heic", heif: "image/heif",
        pdf: "application/pdf",
        mp3: "audio/mpeg", m4a: "audio/mp4", aac: "audio/aac", wav: "audio/wav",
        ogg: "audio/ogg", oga: "audio/ogg", opus: "audio/ogg", flac: "audio/flac",
        aif: "audio/aiff", aiff: "audio/aiff",
        mp4: "video/mp4", m4v: "video/mp4", webm: "video/webm", mov: "video/quicktime",
        ogv: "video/ogg", mkv: "video/x-matroska", avi: "video/x-msvideo"
    }));
    const supportedMimes = new Set(formats.values());
    const textExtensions = new Set([
        "txt", "log", "csv", "tsv", "json", "xml", "yaml", "yml", "toml", "ini",
        "conf", "cfg", "html", "htm", "svg", "css", "js", "ts", "py", "go", "sh",
        "ps1", "sql", "c", "cpp", "h", "java", "rs", "rb", "php"
    ]);

    function previewType(filename, contentType) {
        const extension = filename.includes(".") ? filename.split(".").pop().toLowerCase() : "";
        const declared = (contentType || "").split(";")[0].trim().toLowerCase();

        if (["md", "markdown", "mdown", "mkd"].includes(extension) || declared === "text/markdown") {
            return { kind: "markdown", mime: "text/plain", maxBytes: textLimit };
        }

        // Treat active document types as source text, never as inline HTML or SVG.
        if (textExtensions.has(extension) || declared.startsWith("text/") ||
            ["application/json", "application/xml", "image/svg+xml"].includes(declared)) {
            return { kind: "text", mime: "text/plain", maxBytes: textLimit };
        }

        const mime = formats.get(extension) || (supportedMimes.has(declared) ? declared : "");
        if (!mime) return null;
        return {
            kind: mime === "application/pdf" ? "pdf" : mime.split("/")[0],
            mime,
            maxBytes: mediaLimit
        };
    }

    async function readPreview(response, requestUrl, size, type) {
        if (response.status !== 200 || !response.body) {
            throw new Error("The file is unavailable.");
        }

        const finalUrl = new URL(response.url);
        if (finalUrl.origin === requestUrl.origin) {
            // Gokapi redirects expired or password-protected requests to an HTML page.
            if (finalUrl.href !== requestUrl.href ||
                !/^attachment(?:;|$)/i.test(response.headers.get("Content-Disposition") || "")) {
                throw new Error("The file has expired or requires authentication.");
            }
        } else if (!response.redirected) {
            throw new Error("Unexpected download destination.");
        }

        if (!Number.isSafeInteger(size) || size < 0 || size > type.maxBytes) {
            throw new Error("The file exceeds the preview size limit.");
        }

        const reader = response.body.getReader();
        const chunks = [];
        let received = 0;
        try {
            while (true) {
                const { done, value } = await reader.read();
                if (done) break;
                received += value.byteLength;
                if (received > size || received > type.maxBytes) {
                    await reader.cancel();
                    throw new Error("The file exceeds the preview size limit.");
                }
                chunks.push(value);
            }
        } finally {
            reader.releaseLock();
        }

        if (received !== size) {
            throw new Error("The file was not received completely.");
        }

        return new Blob(chunks, { type: type.mime });
    }

    function element(tag, text, className) {
        const node = document.createElement(tag);
        if (text !== undefined) node.textContent = text;
        if (className) node.className = className;
        return node;
    }

    function plainText(text) {
        const pre = element("pre", text, "mb-0");
        pre.style.whiteSpace = "pre-wrap";
        pre.style.overflowWrap = "anywhere";
        return pre;
    }

    // Render a deliberately limited Markdown subset using DOM nodes only.
    // Raw HTML remains text; external images are never requested.
    function renderMarkdown(text, container) {
        const lines = text.replace(/\r\n?/g, "\n").split("\n");
        if (lines.length > 10000) {
            container.append(element("p", "This document has too many lines for formatted preview."), plainText(text));
            return;
        }

        let inlineBudget = 10000;
        function inline(parent, value) {
            const pattern = /(!?)\[([^\]\n]{1,512})\]\(([^)\s]{1,2048})\)|\x60([^\x60\n]{1,2048})\x60|\*\*([^*\n]{1,2048})\*\*|__([^_\n]{1,2048})__|\*([^*\n]{1,2048})\*|_([^_\n]{1,2048})_/g;
            let position = 0;
            let match;
            while (inlineBudget > 0 && (match = pattern.exec(value))) {
                inlineBudget--;
                parent.append(document.createTextNode(value.slice(position, match.index)));
                let node;
                if (match[2] !== undefined) {
                    // Render images and non-HTTP links as inert text.
                    node = element("span", match[1] ? "[Image: " + match[2] + "]" : match[2]);
                    if (!match[1]) {
                        try {
                            const url = new URL(match[3]);
                            if (url.protocol === "https:" || url.protocol === "http:") {
                                node = element("a", match[2]);
                                node.href = url.href;
                                node.target = "_blank";
                                node.rel = "noopener noreferrer";
                            }
                        } catch {
                            // Relative and invalid URLs remain plain text.
                        }
                    }
                } else if (match[4] !== undefined) {
                    node = element("code", match[4]);
                } else if (match[5] !== undefined || match[6] !== undefined) {
                    node = element("strong", match[5] ?? match[6]);
                } else {
                    node = element("em", match[7] ?? match[8]);
                }
                parent.append(node);
                position = pattern.lastIndex;
            }
            parent.append(document.createTextNode(value.slice(position)));
        }

        function appendBlock(tag, value, className) {
            const node = element(tag, undefined, className);
            inline(node, value);
            container.append(node);
        }

        const listPattern = /^\s{0,3}([-+*]|\d+[.)])\s+(.+)$/;
        const fencePattern = /^\s{0,3}(\x60{3,}|~{3,})/;
        const headingPattern = /^\s{0,3}(#{1,6})\s+(.+)$/;
        const quotePattern = /^\s{0,3}>\s?/;
        const rulePattern = /^\s{0,3}(?:-{3,}|\*{3,}|_{3,})\s*$/;
        const cells = line => line.trim().replace(/^\||\|$/g, "").split("|").map(cell => cell.trim());
        const isTable = index => index + 1 < lines.length && lines[index].includes("|") &&
            lines[index + 1].includes("|") && cells(lines[index + 1]).every(cell => /^:?-{3,}:?$/.test(cell));

        function startsBlock(index) {
            const line = lines[index];
            return !line.trim() || fencePattern.test(line) || headingPattern.test(line) ||
                listPattern.test(line) || quotePattern.test(line) || rulePattern.test(line) || isTable(index);
        }

        for (let i = 0; i < lines.length;) {
            const line = lines[i];
            if (!line.trim()) {
                i++;
                continue;
            }

            const fence = line.match(fencePattern);
            const heading = line.match(headingPattern);
            const list = line.match(listPattern);
            if (fence) {
                const code = [];
                i++;
                while (i < lines.length) {
                    const closing = lines[i].trim();
                    if (closing.length >= fence[1].length &&
                        [...closing].every(character => character === fence[1][0])) {
                        i++;
                        break;
                    }
                    code.push(lines[i++]);
                }
                container.append(plainText(code.join("\n")));
            } else if (heading) {
                appendBlock("h" + heading[1].length, heading[2], "mt-3 mb-2");
                i++;
            } else if (rulePattern.test(line)) {
                container.append(element("hr"));
                i++;
            } else if (quotePattern.test(line)) {
                const quote = [];
                while (i < lines.length && quotePattern.test(lines[i])) {
                    quote.push(lines[i++].replace(quotePattern, ""));
                }
                appendBlock("blockquote", quote.join(" "), "border-start ps-3");
            } else if (list) {
                const ordered = /^\d/.test(list[1]);
                const node = element(ordered ? "ol" : "ul");
                while (i < lines.length) {
                    const item = lines[i].match(listPattern);
                    if (!item || /^\d/.test(item[1]) !== ordered) break;
                    const entry = element("li");
                    inline(entry, item[2]);
                    node.append(entry);
                    i++;
                }
                container.append(node);
            } else if (isTable(i)) {
                const table = element("table", undefined, "table table-dark table-bordered table-sm");
                const head = element("thead");
                const body = element("tbody");
                const row = element("tr");
                for (const cell of cells(lines[i])) {
                    const th = element("th");
                    inline(th, cell);
                    row.append(th);
                }
                head.append(row);
                i += 2;
                while (i < lines.length && lines[i].trim() && lines[i].includes("|")) {
                    const tr = element("tr");
                    for (const cell of cells(lines[i++])) {
                        const td = element("td");
                        inline(td, cell);
                        tr.append(td);
                    }
                    body.append(tr);
                }
                table.append(head, body);
                const wrapper = element("div", undefined, "table-responsive");
                wrapper.append(table);
                container.append(wrapper);
            } else {
                const paragraph = [lines[i++]];
                while (i < lines.length && !startsBlock(i)) paragraph.push(lines[i++]);
                appendBlock("p", paragraph.join(" "));
            }
        }
    }

    function saveFile(url, filename) {
        const link = element("a");
        link.href = url;
        link.download = filename;
        document.body.append(link);
        link.click();
        link.remove();
    }

    async function showPreview(blob, url, type, filename, content, status) {
        if (type.kind === "text" || type.kind === "markdown") {
            const text = await blob.text();
            content.style.maxHeight = "65vh";
            content.style.overflow = "auto";
            content.style.overflowWrap = "anywhere";
            content.classList.add("border", "rounded", "p-3");
            if (type.kind === "text") content.append(plainText(text));
            else renderMarkdown(text, content);
            return;
        }

        if (type.kind === "pdf") {
            const signature = await blob.slice(0, 1024).text();
            if (!signature.includes("%PDF-")) throw new Error("Invalid PDF document.");

            const frame = element("iframe", undefined, "w-100 rounded border");
            frame.title = filename;
            frame.setAttribute("sandbox", "");
            frame.style.height = "65vh";
            frame.src = url;

            const link = element("a", "Open PDF in a new tab", "d-block small mt-2");
            link.href = url;
            link.target = "_blank";
            link.rel = "noopener noreferrer";
            content.append(frame, link);
            return;
        }

        const media = element(type.kind === "image" ? "img" : type.kind, undefined, "w-100 rounded");
        media.style.maxHeight = "65vh";
        media.style.objectFit = "contain";
        if (type.kind === "image") media.alt = filename;
        else {
            media.controls = true;
            media.preload = "metadata";
            if (type.kind === "video") media.playsInline = true;
        }

        media.addEventListener("error", () => {
            status.textContent = "This browser cannot display the file format or codec. You can still save the file.";
            media.hidden = true;
        });
        media.src = url;
        content.append(media);
    }

    function init() {
        const panel = document.getElementById("file-preview");
        if (!panel) return;

        const previewButton = document.getElementById("previewbutton");
        const downloadButton = document.getElementById("downloadbutton");
        const hint = document.getElementById("preview-hint");
        const status = document.getElementById("preview-status");
        const content = document.getElementById("preview-content");
        const { filename, contentType, downloadUrl } = panel.dataset;
        const size = Number(panel.dataset.size);
        const type = previewType(filename, contentType);
        if (!type || !Number.isSafeInteger(size) || size < 0 || size > type.maxBytes) return;

        previewButton.hidden = false;
        hint.hidden = false;

        previewButton.addEventListener("click", async () => {
            previewButton.disabled = true;
            downloadButton.disabled = true;
            panel.hidden = false;
            panel.closest(".file-card").style.maxWidth = "960px";
            status.textContent = "Loading preview...";

            try {
                const requestUrl = new URL(downloadUrl, document.baseURI);
                const response = await fetch(requestUrl, { credentials: "same-origin", cache: "no-store" });
                const blob = await readPreview(response, requestUrl, size, type);

                // Reuse the downloaded bytes, including for single-download shares.
                const saveUrl = URL.createObjectURL(new Blob([blob], { type: "application/octet-stream" }));
                downloadButton.textContent = "Save file";
                downloadButton.onclick = () => saveFile(saveUrl, filename);
                const previewUrl = ["text", "markdown"].includes(type.kind) ? "" : URL.createObjectURL(blob);
                window.addEventListener("pagehide", event => {
                    if (!event.persisted) {
                        URL.revokeObjectURL(saveUrl);
                        if (previewUrl) URL.revokeObjectURL(previewUrl);
                    }
                });
                status.textContent = "";
                try {
                    await showPreview(blob, previewUrl, type, filename, content, status);
                } catch {
                    status.textContent = "Preview unavailable in this browser. You can still save the file.";
                }
            } catch {
                status.textContent = "Unable to load the preview. A download may already have been counted.";
            } finally {
                downloadButton.disabled = false;
                previewButton.hidden = true;
                hint.hidden = true;
            }
        });
    }

    if (typeof module !== "undefined" && module.exports) {
        module.exports = { previewType, readPreview, renderMarkdown };
    } else {
        init();
    }
})();
