"use strict";

function passkeyDecode(value) {
    const base64 = value.replace(/-/g, "+").replace(/_/g, "/");
    return Uint8Array.from(atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, "=")), c => c.charCodeAt(0));
}

function passkeyEncode(value) {
    const bytes = new Uint8Array(value);
    let binary = "";
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function passkeyOptions(options, registration) {
    const value = options.publicKey;
    if (registration && typeof PublicKeyCredential.parseCreationOptionsFromJSON === "function") {
        return PublicKeyCredential.parseCreationOptionsFromJSON(value);
    }
    if (!registration && typeof PublicKeyCredential.parseRequestOptionsFromJSON === "function") {
        return PublicKeyCredential.parseRequestOptionsFromJSON(value);
    }
    const result = {...value, challenge: passkeyDecode(value.challenge)};
    if (registration) result.user = {...value.user, id: passkeyDecode(value.user.id)};
    for (const key of ["allowCredentials", "excludeCredentials"]) {
        if (value[key]) result[key] = value[key].map(item => ({...item, id: passkeyDecode(item.id)}));
    }
    return result;
}

function passkeyResponse(credential) {
    if (typeof credential.toJSON === "function") return credential.toJSON();
    const response = credential.response;
    const result = {
        id: credential.id,
        rawId: passkeyEncode(credential.rawId),
        type: credential.type,
        authenticatorAttachment: credential.authenticatorAttachment,
        clientExtensionResults: credential.getClientExtensionResults(),
        response: {clientDataJSON: passkeyEncode(response.clientDataJSON)}
    };
    if (response.attestationObject) {
        result.response.attestationObject = passkeyEncode(response.attestationObject);
        if (typeof response.getTransports === "function") result.response.transports = response.getTransports();
    } else {
        result.response.authenticatorData = passkeyEncode(response.authenticatorData);
        result.response.signature = passkeyEncode(response.signature);
        result.response.userHandle = response.userHandle ? passkeyEncode(response.userHandle) : null;
    }
    return result;
}

async function passkeyPost(path, data, signal) {
    const response = await fetch(path, {
        method: "POST",
        credentials: "same-origin",
        cache: "no-store",
        redirect: "error",
        headers: {"Content-Type": "application/json", "X-Gokapi-Passkey": "1"},
        body: JSON.stringify(data),
        signal
    });
    let result;
    try { result = await response.json(); } catch { throw new Error("Unable to complete the request. Please reload and try again."); }
    if (!response.ok) throw new Error(result.error || "Authentication failed. Please try again.");
    return result;
}

function passkeyMessage(error) {
    if (error.name === "NotAllowedError" || error.name === "AbortError") {
        return "Passkey request cancelled or timed out. Please try again.";
    }
    if (error.name === "InvalidStateError") return "This passkey may already be registered.";
    return error.message || "Unable to complete the passkey request.";
}

function passkeySupported() {
    return window.isSecureContext && typeof PublicKeyCredential !== "undefined" && !!navigator.credentials;
}

function setupPasskeyLogin() {
    const section = document.getElementById("passkey-login");
    if (!section || !passkeySupported()) return;
    const button = document.getElementById("passkey-login-button");
    const status = document.getElementById("passkey-login-status");
    section.hidden = false;
    let controller;
    let pending;
    async function login(conditional, signal) {
        const options = await passkeyPost("./login/passkey/begin", {conditional}, signal);
        const request = {publicKey: passkeyOptions(options, false), signal};
        if (conditional) request.mediation = "conditional";
        const credential = await navigator.credentials.get(request);
        if (!credential) throw new Error("No passkey selected.");
        await passkeyPost("./login/passkey/finish", passkeyResponse(credential), signal);
        window.location.assign("./admin");
    }
    function start(conditional) {
        controller = new AbortController();
        const signal = controller.signal;
        pending = login(conditional, signal).catch(error => {
            if (!conditional && !signal.aborted) status.textContent = passkeyMessage(error);
        });
        return pending;
    }
    button.addEventListener("click", async () => {
        button.disabled = true;
        status.textContent = "";
        if (controller) controller.abort();
        if (pending) await pending;
        try { await start(false); } finally { button.disabled = false; }
    });
    document.getElementById("form").addEventListener("submit", () => {
        if (controller) controller.abort();
    });
    if (typeof PublicKeyCredential.isConditionalMediationAvailable === "function") {
        PublicKeyCredential.isConditionalMediationAvailable().then(available => {
            if (available && !controller && !button.disabled) start(true);
        }).catch(() => {});
    }
}

function setupPasskeySettings() {
    const section = document.getElementById("passkey-settings");
    if (!section) return;
    const status = document.getElementById("passkey-settings-status");
    let busy = false;
    if (!passkeySupported()) {
        document.getElementById("passkey-add").hidden = true;
        status.textContent = "This browser cannot register passkeys. Existing passkeys can still be managed.";
    }
    section.querySelectorAll("form[data-passkey-action]").forEach(form => {
        form.addEventListener("submit", async event => {
            event.preventDefault();
            if (busy) return;
            const action = form.dataset.passkeyAction;
            if ((action === "delete" || action === "reset") && !window.confirm("Remove the selected passkey(s) and revoke existing sessions?")) return;
            busy = true;
            const buttons = section.querySelectorAll('button[type="submit"]');
            buttons.forEach(button => button.disabled = true);
            status.textContent = "";
            const fields = Object.fromEntries(new FormData(form));
            if (fields.target) fields.target = Number(fields.target);
            try {
                const base = "./account/security/passkey/";
                if (action === "register") {
                    const options = await passkeyPost(base + "register/begin", fields);
                    const credential = await navigator.credentials.create({publicKey: passkeyOptions(options, true)});
                    if (!credential) throw new Error("No passkey created.");
                    await passkeyPost(base + "register/finish", passkeyResponse(credential));
                } else {
                    await passkeyPost(base + action, fields);
                }
                window.location.assign(new URL("./account/security", document.baseURI));
            } catch (error) {
                status.textContent = passkeyMessage(error);
                form.querySelectorAll('input[type="password"], input[name="code"]').forEach(input => input.value = "");
            } finally {
                busy = false;
                buttons.forEach(button => button.disabled = false);
            }
        });
    });
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {passkeyDecode, passkeyEncode, passkeyOptions, passkeyResponse};
} else {
    setupPasskeyLogin();
    setupPasskeySettings();
}
