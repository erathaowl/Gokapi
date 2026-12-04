const test = require("node:test");
const assert = require("node:assert/strict");
const {passkeyDecode, passkeyEncode, passkeyOptions, passkeyResponse} = require("../internal/webserver/web/static/js/passkey.js");

test("base64url binary conversion", () => {
    const bytes = Uint8Array.from([0, 1, 127, 128, 255, 254]);
    assert.deepEqual(passkeyDecode(passkeyEncode(bytes)), bytes);
    assert.equal(passkeyEncode(Uint8Array.from([255, 255])), "__8");
});

test("convert registration and assertion options on older browsers", () => {
    global.PublicKeyCredential = {};
    const registration = passkeyOptions({publicKey:{challenge:"AQID", user:{id:"BAU", name:"test"}, excludeCredentials:[{type:"public-key",id:"Bgc"}]}}, true);
    assert.deepEqual([...registration.challenge], [1,2,3]);
    assert.deepEqual([...registration.user.id], [4,5]);
    assert.deepEqual([...registration.excludeCredentials[0].id], [6,7]);
    const assertion = passkeyOptions({publicKey:{challenge:"AQID",allowCredentials:[{id:"BAU",type:"public-key"}]}}, false);
    assert.deepEqual([...assertion.allowCredentials[0].id], [4,5]);
});

test("serialize an assertion and registration without toJSON", () => {
    const credential = {id:"AQ", rawId:Uint8Array.of(1).buffer, type:"public-key", getClientExtensionResults:()=>({}),
        response:{clientDataJSON:Uint8Array.of(2).buffer, authenticatorData:Uint8Array.of(3).buffer, signature:Uint8Array.of(4).buffer, userHandle:Uint8Array.of(5).buffer}};
    assert.deepEqual(passkeyResponse(credential).response, {clientDataJSON:"Ag",authenticatorData:"Aw",signature:"BA",userHandle:"BQ"});
    credential.response = {clientDataJSON:Uint8Array.of(2).buffer,attestationObject:Uint8Array.of(6).buffer,getTransports:()=>["internal"]};
    assert.deepEqual(passkeyResponse(credential).response, {clientDataJSON:"Ag",attestationObject:"Bg",transports:["internal"]});
});
