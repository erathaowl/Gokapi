const {chromium, webkit} = require("playwright");
const assert = require("node:assert/strict");

async function main() {
    const [base] = process.argv.slice(2);
    for (const engine of [chromium, webkit]) {
        const browser = await engine.launch({headless: true});
        try {
            const context = await browser.newContext({ignoreHTTPSErrors: true, viewport: {width: 390, height: 844}});
            const guest = await browser.newContext({ignoreHTTPSErrors: true});
            const page = await context.newPage();
            const publicPage = await guest.newPage();
            await page.goto(base + "/login");
            await page.locator("#username").fill("test");
            await page.locator("#password").fill("adminadmin");
            await Promise.all([page.waitForURL(base + "/admin"), page.locator("#submitbutton").click()]);
            await page.getByRole("link", {name: "Appearance"}).click();
            await page.waitForURL(base + "/appearance");
            assert.equal(await page.locator("html").getAttribute("data-gokapi-theme"), null);
            const editor = page.locator("#appearance-form");
            assert.ok((await editor.boundingBox()).width <= 390, "editor must fit mobile viewport");
            await page.locator("#theme-preset").selectOption("forest");
            assert.equal(await page.locator("html").getAttribute("data-gokapi-theme"), "custom");
            assert.equal(await page.locator("body").evaluate(el => getComputedStyle(el).backgroundColor), "rgb(20, 37, 29)");
            await publicPage.goto(base + "/login");
            assert.equal(await publicPage.locator("html").getAttribute("data-gokapi-theme"), null, "preview is local");
            await Promise.all([page.waitForURL(base + "/appearance?saved=1"), page.locator("#theme-save").click()]);
            assert.equal(await page.getByRole("status").filter({hasText: "Appearance saved."}).count(), 1);
            await publicPage.reload();
            assert.equal(await publicPage.locator("meta[name=theme-color]").getAttribute("content"), "#14251d");
            assert.equal(await publicPage.locator("body").evaluate(el => getComputedStyle(el).backgroundColor), "rgb(20, 37, 29)");
            assert.match(await publicPage.locator("body").evaluate(el => getComputedStyle(el).backgroundImage), /theme\/background\/forest/);
            const security = await page.goto(base + "/account/security");
            assert.equal(security.status(), 200);
            assert.equal(await page.locator("meta[name=theme-color]").getAttribute("content"), "#14251d");
            assert.equal(await page.locator("body").evaluate(el => getComputedStyle(el).backgroundColor), "rgb(20, 37, 29)");
            await page.goto(base + "/appearance");
            await page.locator("#theme-image").selectOption("upload");
            const buffer = await page.evaluate(() => {
                const canvas = document.createElement("canvas");
                canvas.width = canvas.height = 4;
                canvas.getContext("2d").fillRect(0,0,4,4);
                return canvas.toDataURL("image/png").split(",")[1];
            });
            await page.locator("#theme-image-file").setInputFiles({name: "background.png", mimeType: "image/png", buffer: Buffer.from(buffer,"base64")});
            await Promise.all([page.waitForURL(base + "/appearance?saved=1"), page.locator("#theme-save").click()]);
            const image = await page.locator("#theme-image").inputValue();
            assert.match(image, /^custom-[0-9a-f]{64}$/);
            const response = await guest.request.get(base + "/theme/background/" + image);
            assert.equal(response.status(), 200);
            assert.equal(response.headers()["content-type"], "image/jpeg");
            await page.locator("#theme-preset").selectOption("burgundy");
            await page.getByRole("link", {name: "Cancel"}).click();
            assert.equal(await page.locator("#theme-image").inputValue(), image);
            await Promise.all([page.waitForURL(base + "/appearance?saved=1"), page.getByRole("button", {name: "Reset defaults"}).click()]);
            await publicPage.reload();
            assert.equal(await publicPage.locator("html").getAttribute("data-gokapi-theme"), null);
            assert.equal((await guest.request.get(base + "/theme/background/" + image)).status(), 404);

            await publicPage.locator("#username").fill("user");
            await publicPage.locator("#password").fill("useruser");
            await Promise.all([publicPage.waitForURL(base + "/admin"), publicPage.locator("#submitbutton").click()]);
            assert.equal(await publicPage.getByRole("link", {name: "Appearance"}).count(), 0);
            assert.equal((await publicPage.goto(base + "/appearance")).status(), 403);
            console.log(engine.name(), "mobile preview, saving, custom image, reset, permissions, and prefix passed");
        } finally {
            await browser.close();
        }
    }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
