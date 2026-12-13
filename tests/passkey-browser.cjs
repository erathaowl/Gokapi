const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const {createHmac} = require("node:crypto");

function totpCode(secret) {
    const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
    const bits = [...secret].map(c => alphabet.indexOf(c).toString(2).padStart(5, "0")).join("");
    const key = Buffer.from(bits.match(/.{8}/g).map(byte => parseInt(byte, 2)));
    const counter = Buffer.alloc(8);
    counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
    const hash = createHmac("sha1", key).update(counter).digest();
    const offset = hash[hash.length - 1] & 15;
    return String((hash.readUInt32BE(offset) & 0x7fffffff) % 1000000).padStart(6, "0");
}

async function main() {
    const [origin, username, password] = process.argv.slice(2);
    const browser = await chromium.launch({headless:true, args:["--ignore-certificate-errors"]});
    try {
        const context = await browser.newContext({ignoreHTTPSErrors:true});
        const page = await context.newPage();
        const cdp = await context.newCDPSession(page);
        await cdp.send("WebAuthn.enable");
        await cdp.send("WebAuthn.addVirtualAuthenticator", {options:{
            protocol:"ctap2", transport:"internal", hasResidentKey:true,
            hasUserVerification:true, isUserVerified:true, automaticPresenceSimulation:true
        }});
        await page.goto(origin+"/login");
        await page.locator("#username").fill(username);
        await page.locator("#password").fill(password);
        await Promise.all([page.waitForURL("**/admin"),page.locator("#submitbutton").click()]);
        await page.goto(origin+"/account/security");
        await page.locator("#passkey-add summary").click();
        const register = page.locator('form[data-passkey-action="register"]');
        await register.locator('input[name="name"]').fill("Virtual authenticator");
        await register.locator('input[name="password"]').fill(password);
        await register.getByRole("button",{name:"Add passkey"}).click();
        await page.getByText("Virtual authenticator",{exact:true}).waitFor();
        const successfulAssertion = response => response.url().endsWith("/login/passkey/finish") &&
            response.request().method() === "POST" && response.status() === 200;
        assert.equal(await page.evaluate(() => PublicKeyCredential.isConditionalMediationAvailable()), true,
            "The pinned browser must support conditional mediation");
        await Promise.all([
            page.waitForResponse(successfulAssertion),
            page.goto(origin+"/logout")
        ]);
        await page.waitForURL("**/admin");
        assert.match(await page.locator("body").innerText(),/Authenticated dashboard/);
        console.log("Conditional mediation login passed");

        // Test the explicit button independently of the automatic conditional request.
        await page.addInitScript(() => {
            if (typeof PublicKeyCredential !== "undefined") {
                Object.defineProperty(PublicKeyCredential, "isConditionalMediationAvailable", {
                    configurable: true, value: async () => false
                });
            }
        });
        await page.goto(origin+"/logout");
        await page.waitForURL("**/login");
        await Promise.all([
            page.waitForResponse(successfulAssertion),
            page.waitForURL("**/admin"),
            page.getByRole("button",{name:"Sign in with passkey"}).click()
        ]);
        assert.match(await page.locator("body").innerText(),/Authenticated dashboard/);
        await page.goto(origin+"/account/security");
        await page.getByText("Rename",{exact:true}).click();
        const rename = page.locator('form[data-passkey-action="rename"]');
        await rename.locator('input[name="name"]').fill("Renamed authenticator");
        await rename.getByRole("button",{name:"Save name"}).click();
        await page.getByText("Renamed authenticator",{exact:true}).waitFor();
        await page.getByText("Remove",{exact:true}).click();
        const remove = page.locator('form[data-passkey-action="delete"]');
        await remove.locator('input[name="password"]').fill(password);
        page.once("dialog", dialog => dialog.accept());
        await remove.getByRole("button",{name:"Remove passkey"}).click();
        await page.getByText("No passkeys registered.",{exact:true}).waitFor();
        console.log("Chromium virtual authenticator enrollment, passwordless login, rename and removal passed");

        // TOTP confirmation renders the security page at a POST-only URL.
        const setup = page.locator('form[action="./account/security/totp/setup"]');
        await setup.locator('input[name="password"]').fill(password);
        await setup.getByRole("button", {name:"Enable TOTP"}).click();
        const secret = (await page.locator("p").filter({hasText:"Manual secret:"}).locator("code").innerText()).trim();
        await page.locator("#confirm-code").fill(totpCode(secret));
        await Promise.all([
            page.waitForURL(origin+"/account/security/totp/confirm"),
            page.getByRole("button", {name:"Confirm and enable"}).click()
        ]);
        const recoveryCodes = (await page.locator("#recovery-codes").innerText()).trim().split(/\s+/);
        assert.equal(recoveryCodes.length, 10);
        assert.equal(page.url(), origin+"/account/security/totp/confirm");

        await page.locator("#passkey-add summary").click();
        await register.locator('input[name="name"]').fill("TOTP enrollment passkey");
        await register.locator('input[name="password"]').fill(password);
        await register.locator('input[name="code"]').fill(recoveryCodes[0]);
        await Promise.all([
            page.waitForURL(origin+"/account/security"),
            register.getByRole("button", {name:"Add passkey"}).click()
        ]);
        await page.getByText("TOTP enrollment passkey", {exact:true}).waitFor();
        assert.equal(page.url(), origin+"/account/security");

        await page.getByText("Remove", {exact:true}).click();
        await remove.locator('input[name="password"]').fill(password);
        await remove.locator('input[name="code"]').fill(recoveryCodes[1]);
        page.once("dialog", dialog => dialog.accept());
        await remove.getByRole("button", {name:"Remove passkey"}).click();
        await page.getByText("No passkeys registered.", {exact:true}).waitFor();
        console.log("Passkey enrollment from the TOTP confirmation page passed");
    } finally {
        await browser.close();
    }
}

main().catch(error => {console.error(error);process.exitCode=1;});
