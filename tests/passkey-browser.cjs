const {chromium} = require("playwright");
const assert = require("node:assert/strict");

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
        await page.goto(origin+"/logout");
        await page.waitForURL("**/login");
        await Promise.all([page.waitForURL("**/admin"),page.getByRole("button",{name:"Sign in with passkey"}).click()]);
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
    } finally {
        await browser.close();
    }
}

main().catch(error => {console.error(error);process.exitCode=1;});
