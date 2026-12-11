const { chromium } = require("playwright");
const assert = require("node:assert/strict");

async function main() {
    const [origin, password] = process.argv.slice(2);
    const browser = await chromium.launch({headless: true, args: ["--ignore-certificate-errors"]});
    try {
        const context = await browser.newContext({ignoreHTTPSErrors: true});
        const adminContext = await browser.newContext({ignoreHTTPSErrors: true});
        const page = await context.newPage();
        const admin = await adminContext.newPage();
        page.on("pageerror", error => console.error("Page error:", error.message));
        page.on("console", message => { if (message.type() === "error") console.error("Browser:", message.text()); });
        page.on("response", response => { if (response.status() >= 400) console.error("HTTP", response.status(), new URL(response.url()).pathname); });
        admin.on("pageerror", error => console.error("Admin error:", error.message));
        async function login(p, name, setup = false) {
            await p.goto(origin + "/login");
            await p.locator("#username").fill(name);
            await p.locator("#password").fill(password);
            await Promise.all([p.waitForURL(setup ? "**/e2eSetup" : "**/admin"), p.locator("#submitbutton").click()]);
            if (setup) {
                await p.locator("#genbutton").click();
                await p.waitForURL("**/admin");
            }
            await p.waitForFunction(() => window.dropzoneObject && !document.getElementById("pasteClipboardButton").disabled);
        }
        async function logout(p) {
            await p.goto(origin + "/logout");
            await p.waitForURL("**/login");
        }
        async function upload(p, filename, content, encrypted, paste = false) {
            // The test downloads each encrypted file several times.
            // Set the allowance explicitly rather than depending on server defaults.
            await p.locator("#enableDownloadLimit").uncheck();
            const queued = await p.evaluate(({filename, content, paste}) => {
                const file = new File([content], filename, {type: "text/plain"});
                if (paste) {
                    // A focused input intentionally suppresses global clipboard uploads.
                    document.activeElement?.blur();
                    const data = new DataTransfer();
                    data.items.add(file);
                    const event = new ClipboardEvent("paste", {clipboardData: data, bubbles: true, cancelable: true});
                    document.body.dispatchEvent(event);
                    if (!event.defaultPrevented) throw new Error("Clipboard upload was not handled");
                } else {
                    dropzoneObject.addFile(file);
                }
                return dropzoneObject.files.some(item => item === file);
            }, {filename, content, paste});
            assert.equal(queued, true, "File must be queued for upload");
            console.log("Queued", filename, encrypted ? "E2EE" : "plaintext");
            try {
                await p.waitForFunction(({filename, encrypted}) => [...document.querySelectorAll("#downloadtable tr")].some(row =>
                    row.querySelector("td")?.textContent === filename &&
                    row.querySelector("a[id^='url-href-']")?.getAttribute("href")?.includes("#") === encrypted
                ), {filename, encrypted}, {timeout: 60000});
            } catch (error) {
                const state = await p.evaluate(() => ({
                    queue: dropzoneObject.files.map(file => ({name: file.name, status: file.status})),
                    error: document.getElementById("errormessage")?.textContent,
                    clipboard: document.getElementById("pasteClipboardStatus")?.textContent
                }));
                console.error("Upload state:", JSON.stringify(state));
                throw error;
            }
            console.log("Uploaded", filename);
            return p.evaluate(filename => [...document.querySelectorAll("#downloadtable tr")]
                .find(row => row.querySelector("td")?.textContent === filename)
                .querySelector("a[id^='url-href-']").href, filename);
        }
        async function rawFile(link) {
            const id = new URL(link).searchParams.get("id");
            assert.ok(id);
            const response = await context.request.get(origin + "/downloadFile?id=" + id, {maxRedirects: 0});
            assert.equal(response.status(), 200, "Raw download must not redirect to an error page");
            return response.body();
        }
        async function decrypt(link) {
            const response = await page.goto(link);
            assert.equal(response.status(), 200);
            assert.equal(new URL(page.url()).pathname, "/d", "Download page must remain accessible");
            await page.waitForFunction(() => typeof GokapiDecrypt === "function");
            return page.evaluate(async () => {
                const id = new URL(location.href).searchParams.get("id");
                const key = sessionStorage.getItem("key-" + id);
                if (!key) throw new Error("Missing decryption key from URL fragment");
                const response = await GokapiDecrypt(key, "./downloadFile?id=" + id);
                return response.text();
            });
        }
        await login(admin, "policy-browser-admin");
        await admin.goto(origin + "/users");
        await admin.getByLabel("Encryption for policy-browser-e2ee", {exact: true}).waitFor();
        async function setPolicy(mode) {
            admin.once("dialog", dialog => dialog.accept());
            const response = admin.waitForResponse(r => r.url().endsWith("/api/user/encryption"));
            await admin.getByLabel("Encryption for policy-browser-e2ee", {exact: true}).selectOption(mode);
            assert.equal((await response).status(), 200);
        }
        const prefix = "Mixed encryption test ";
        const payload = prefix + "x".repeat(2 * 1024 * 1024 - prefix.length);
        await login(page, "policy-browser-plain");
        const plainLink = await upload(page, "plain-test.txt", payload, false, true);
        assert.equal((await rawFile(plainLink)).toString(), payload);
        await logout(page);
        await login(page, "policy-browser-e2ee", true);
        const firstKey = await page.evaluate(() => ({
            id: window.gokapiUserId,
            key: localStorage.getItem("gokapi:e2e:" + window.gokapiUserId)
        }));
        assert.ok(firstKey.key);
        const secureLink = await upload(page, "encrypted-test.txt", payload, true, true);
        const ciphertext = await rawFile(secureLink);
        assert.ok(ciphertext.length > Buffer.byteLength(payload), "Ciphertext must include authenticated encryption overhead");
        assert.notEqual(ciphertext.toString(), payload);
        assert.equal(await decrypt(secureLink), payload);
        console.log("WASM decryption matches the original payload");
        await logout(page);

        // A second encrypted account on the same origin must get a different key.
        await login(page, "policy-browser-e2ee2", true);
        const secondKey = await page.evaluate(() => localStorage.getItem("gokapi:e2e:" + window.gokapiUserId));
        assert.ok(secondKey && secondKey !== firstKey.key);
        await logout(page);
        await login(page, "policy-browser-e2ee");
        assert.equal(await page.evaluate(() => localStorage.getItem("gokapi:e2e:" + window.gokapiUserId)), firstKey.key);
        await page.evaluate(({id, key}) => {
            localStorage.removeItem("gokapi:e2e:" + id);
            localStorage.setItem("e2ekey", key);
        }, firstKey);
        await page.reload();
        await page.waitForFunction(() => e2eeReady);
        assert.equal(await page.evaluate(() => localStorage.getItem("e2ekey")), null);
        assert.equal(await page.evaluate(() => localStorage.getItem("gokapi:e2e:" + window.gokapiUserId)), firstKey.key);

        await setPolicy("plain");
        await page.reload();
        await page.waitForFunction(() => !isE2EEnabled && e2eeReady);
        await page.getByText("encrypted-test.txt", {exact: true}).waitFor();
        const afterChange = await upload(page, "after-change.txt", "now plaintext", false);
        assert.equal((await rawFile(afterChange)).toString(), "now plaintext");
        await setPolicy("e2ee");
        await page.reload();
        await page.waitForFunction(() => isE2EEnabled && e2eeReady);
        assert.equal(await page.evaluate(() => localStorage.getItem("gokapi:e2e:" + window.gokapiUserId)), firstKey.key);
        await page.getByText("after-change.txt", {exact: true}).waitFor();
        assert.equal(await decrypt(secureLink), payload);
        console.log("Mixed policies, multi-chunk clipboard uploads, WASM decryption, key isolation, migration and policy transitions passed");
    } finally {
        await browser.close();
    }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
