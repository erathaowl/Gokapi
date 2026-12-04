//go:build !integration && test

package webserver

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/forceu/gokapi/internal/configuration"
	"github.com/forceu/gokapi/internal/configuration/database"
	"github.com/forceu/gokapi/internal/models"
	"github.com/forceu/gokapi/internal/webserver/authentication/sessionmanager"
	"github.com/forceu/gokapi/internal/webserver/authentication/passkey"
	"github.com/forceu/gokapi/internal/webserver/authentication/totp"
	"github.com/fxamacker/cbor/v2"
)

const passkeyTestOrigin = "https://passkeys.example.test"
const passkeyTestRPID = "passkeys.example.test"

type softwarePasskey struct {
	key *ecdsa.PrivateKey
	id []byte
	handle string
	count uint32
}

func pkBase64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func pkJSON(t *testing.T, data any) []byte {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil { t.Fatal(err) }
	return raw
}

func pkCBOR(t *testing.T, data any) []byte {
	t.Helper()
	raw, err := cbor.Marshal(data)
	if err != nil { t.Fatal(err) }
	return raw
}

func pkRequest(t *testing.T, path string, body any, cookies ...*http.Cookie) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, passkeyTestOrigin+path, bytes.NewReader(pkJSON(t, body)))
	r.Header.Set("Content-Type","application/json")
	r.Header.Set("Origin",passkeyTestOrigin)
	r.Header.Set("X-Gokapi-Passkey","1")
	for _, c := range cookies { if c != nil { r.AddCookie(c) } }
	return r
}

func pkCall(t *testing.T, handler http.HandlerFunc, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler(w, pkRequest(t,path,body,cookies...))
	return w
}

func pkOptions(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if w.Code != http.StatusOK { t.Fatalf("options: %d %s", w.Code,w.Body.String()) }
	var result struct { PublicKey map[string]any `json:"publicKey"` }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.PublicKey == nil { t.Fatal("invalid options",err) }
	return result.PublicKey
}

func pkClientData(t *testing.T, kind, challenge, origin string) []byte {
	return pkJSON(t,map[string]any{"type":kind,"challenge":challenge,"origin":origin,"crossOrigin":false})
}

func (a *softwarePasskey) registration(t *testing.T, options map[string]any) map[string]any {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
	if err != nil { t.Fatal(err) }
	a.key=key
	a.id=make([]byte,32)
	if _,err=rand.Read(a.id);err!=nil { t.Fatal(err) }
	a.handle=options["user"].(map[string]any)["id"].(string)
	publicKey := pkCBOR(t,map[int]any{1:2,3:-7,-1:1,-2:key.X.FillBytes(make([]byte,32)),-3:key.Y.FillBytes(make([]byte,32))})
	rpHash:=sha256.Sum256([]byte(passkeyTestRPID))
	// UP, UV, AT; zero sign count and AAGUID; credential ID and COSE key.
	data:=append([]byte{},rpHash[:]...)
	data=append(data,0x45,0,0,0,0)
	data=append(data,make([]byte,16)...)
	data=binary.BigEndian.AppendUint16(data,uint16(len(a.id)))
	data=append(data,a.id...)
	data=append(data,publicKey...)
	attestation:=pkCBOR(t,map[string]any{"fmt":"none","attStmt":map[string]any{},"authData":data})
	client:=pkClientData(t,"webauthn.create",options["challenge"].(string),passkeyTestOrigin)
	return map[string]any{"id":pkBase64(a.id),"rawId":pkBase64(a.id),"type":"public-key","clientExtensionResults":map[string]any{},
		"response":map[string]any{"clientDataJSON":pkBase64(client),"attestationObject":pkBase64(attestation),"transports":[]string{"internal"}}}
}

func (a *softwarePasskey) assertion(t *testing.T, options map[string]any, origin, rpID string, flags byte, corrupt bool) map[string]any {
	t.Helper()
	a.count++
	rpHash:=sha256.Sum256([]byte(rpID))
	data:=append([]byte{},rpHash[:]...)
	data=append(data,flags)
	data=binary.BigEndian.AppendUint32(data,a.count)
	client:=pkClientData(t,"webauthn.get",options["challenge"].(string),origin)
	clientHash:=sha256.Sum256(client)
	digest:=sha256.Sum256(append(append([]byte{},data...),clientHash[:]...))
	signature,err:=ecdsa.SignASN1(rand.Reader,a.key,digest[:])
	if err!=nil {t.Fatal(err)}
	if corrupt { signature[len(signature)-1]^=1 }
	return map[string]any{"id":pkBase64(a.id),"rawId":pkBase64(a.id),"type":"public-key","clientExtensionResults":map[string]any{},
		"response":map[string]any{"clientDataJSON":pkBase64(client),"authenticatorData":pkBase64(data),"signature":pkBase64(signature),"userHandle":a.handle}}
}

func TestPasskeyAuthenticationLifecycle(t *testing.T) {
	config:=configuration.Get()
	oldURL:=config.ServerUrl
	config.ServerUrl=passkeyTestOrigin+"/"
	t.Cleanup(func(){config.ServerUrl=oldURL})
	if !configuration.PasskeysAvailable() { t.Fatal("passkey test requires HTTPS and internal auth") }
	const username="passkey-flow-test"
	const password="passkey-test-password"
	database.SaveUser(models.User{Name:username,Password:configuration.HashPassword(password,false,""),UserLevel:models.UserLevelUser},true)
	user,ok:=database.GetUserByName(username)
	if !ok {t.Fatal("missing account")}
	t.Cleanup(func(){totp.RevokeAccess(user.Id);database.DeleteApiKey("pk-permanent");database.DeleteUser(user.Id)})
	rec:=httptest.NewRecorder()
	sessionmanager.CreateSessionForGeneration(rec,user.Id,"")
	oldSession:=totpResponseCookie(rec,"session_token")
	if oldSession==nil {t.Fatal("missing password session")}
	database.SaveApiKey(models.ApiKey{Id:"pk-temp",PublicId:"pk-temp",UserId:user.Id,IsSystemKey:true,Expiry:time.Now().Add(time.Minute).Unix()})
	database.SaveApiKey(models.ApiKey{Id:"pk-permanent",PublicId:"pk-permanent",UserId:user.Id})
	registerBegin:=requireLogin(beginPasskeyRegistration,false,false)
	registerFinish:=requireLogin(finishPasskeyRegistration,false,false)
	mutate:=requireLogin(changePasskeys,false,false)
	const regBegin="/account/security/passkey/register/begin"
	const regFinish="/account/security/passkey/register/finish"
	const loginBegin="/login/passkey/begin"
	const loginFinish="/login/passkey/finish"
	if w:=pkCall(t,registerBegin,regBegin,map[string]any{"name":"Device","password":"wrong"},oldSession);w.Code!=http.StatusUnauthorized {t.Fatal("wrong password accepted",w.Code)}
	csrf:=pkRequest(t,loginBegin,map[string]any{})
	csrf.Header.Set("Origin","https://evil.example")
	w:=httptest.NewRecorder()
	beginPasskeyLogin(w,csrf)
	if w.Code!=http.StatusForbidden {t.Fatal("cross-origin request accepted")}
	w=pkCall(t,registerBegin,regBegin,map[string]any{"name":"Device","password":password},oldSession)
	options:=pkOptions(t,w)
	pending:=totpResponseCookie(w,passkeyCookie)
	if pending==nil||!pending.HttpOnly||!pending.Secure||pending.SameSite!=http.SameSiteStrictMode {t.Fatal("unsafe enrollment challenge")}
	var authenticator softwarePasskey
	registration:=authenticator.registration(t,options)
	w=pkCall(t,registerFinish,regFinish,registration,oldSession,pending)
	if w.Code!=http.StatusOK {t.Fatalf("registration failed: %d %s",w.Code,w.Body.String())}
	session:=totpResponseCookie(w,"session_token")
	if session==nil {t.Fatal("registration did not renew session")}
	state,err:=database.GetTotp(user.Id)
	if err!=nil||len(state.Passkeys)!=1||state.Passkeys[0].Name!="Device"||state.Generation=="" {t.Fatal("credential was not stored",err)}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,oldSession),false,0);ok {t.Fatal("previous session still active")}
	if _,ok:=database.GetApiKey("pk-temp");ok {t.Fatal("temporary token still active")}
	if _,ok:=database.GetApiKey("pk-permanent");!ok {t.Fatal("permanent API key removed")}
	if w=pkCall(t,registerFinish,regFinish,registration,session,pending);w.Code==http.StatusOK {t.Fatal("registration replay accepted")}

	startLogin:=func()(map[string]any,*http.Cookie) {
		t.Helper()
		w:=pkCall(t,beginPasskeyLogin,loginBegin,map[string]any{})
		options:=pkOptions(t,w)
		return options,totpResponseCookie(w,passkeyCookie)
	}
	for _,tc:=range []struct{name,origin,rpID string;flags byte;corrupt bool}{
		{"wrong origin","https://evil.example",passkeyTestRPID,5,false},
		{"wrong RP",passkeyTestOrigin,"evil.example",5,false},
		{"missing UV",passkeyTestOrigin,passkeyTestRPID,1,false},
		{"invalid signature",passkeyTestOrigin,passkeyTestRPID,5,true},
	} {
		opts,challenge:=startLogin()
		body:=authenticator.assertion(t,opts,tc.origin,tc.rpID,tc.flags,tc.corrupt)
		w:=pkCall(t,finishPasskeyLogin,loginFinish,body,challenge)
		if w.Code==http.StatusOK||totpResponseCookie(w,"session_token")!=nil {t.Fatal("accepted "+tc.name)}
	}
	opts,challenge:=startLogin()
	assertion:=authenticator.assertion(t,opts,passkeyTestOrigin,passkeyTestRPID,5,false)
	w=pkCall(t,finishPasskeyLogin,loginFinish,assertion,challenge)
	if w.Code!=http.StatusOK {t.Fatalf("valid assertion failed: %d %s",w.Code,w.Body.String())}
	passkeySession:=totpResponseCookie(w,"session_token")
	if passkeySession==nil||!strings.HasPrefix(passkeySession.Value,"pk-") {t.Fatal("passkey session missing")}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,passkeySession),false,0);!ok {t.Fatal("invalid passkey session")}
	// Disabling through a non-HTTPS URL at startup must make a prior session
	// permanently unusable, even when HTTPS and the same RP are restored.
	config.ServerUrl="http://passkeys.example.test/"
	if err:=passkey.ReconcileOrigin();err!=nil {t.Fatal(err)}
	config.ServerUrl=passkeyTestOrigin+"/"
	if err:=passkey.ReconcileOrigin();err!=nil {t.Fatal(err)}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,passkeySession),false,0);ok {t.Fatal("passkey session resurrected after origin change")}
	if w=pkCall(t,finishPasskeyLogin,loginFinish,assertion,challenge);w.Code==http.StatusOK {t.Fatal("assertion replay accepted")}
	state,err=database.GetTotp(user.Id)
	if err!=nil||state.Passkeys[0].LastUsedAt==0 {t.Fatal("usage not persisted",err)}

	// Enrollment of TOTP must preserve existing passkeys and revoke old sessions.
	secret:=totp.GenerateSecret()
	step:=time.Now().Unix()/totp.Period
	enabled,recovery,valid,err:=totp.Enroll(user.Id,state.Generation,secret,testTotpCode(secret,step),time.Now())
	if err!=nil||!valid||len(enabled.Passkeys)!=1||!enabled.Enabled() {t.Fatal("TOTP enrollment lost passkeys",err)}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,passkeySession),false,0);ok {t.Fatal("old passkey session survived TOTP change")}
	// Forced password changes block otherwise valid passkey assertions.
	current, _ := database.GetUser(user.Id)
	current.ResetPassword = true
	database.SaveUser(current,false)
	opts,challenge=startLogin()
	w=pkCall(t,finishPasskeyLogin,loginFinish,authenticator.assertion(t,opts,passkeyTestOrigin,passkeyTestRPID,5,false),challenge)
	if w.Code==http.StatusOK {t.Fatal("forced password reset bypassed")}
	current.ResetPassword = false
	database.SaveUser(current,false)
	opts,challenge=startLogin()
	w=pkCall(t,finishPasskeyLogin,loginFinish,authenticator.assertion(t,opts,passkeyTestOrigin,passkeyTestRPID,5,false),challenge)
	if w.Code!=http.StatusOK {t.Fatal("passkey cannot replace password + TOTP",w.Body.String())}
	session=totpResponseCookie(w,"session_token")
	// Register a second credential with fresh password and a recovery code.
	w=pkCall(t,registerBegin,regBegin,map[string]any{"name":"Second device","password":password,"code":recovery[1]},session)
	secondOptions:=pkOptions(t,w)
	if secondOptions["user"].(map[string]any)["id"]!=authenticator.handle {t.Fatal("unstable account handle")}
	var second softwarePasskey
	w=pkCall(t,registerFinish,regFinish,second.registration(t,secondOptions),session,totpResponseCookie(w,passkeyCookie))
	if w.Code!=http.StatusOK {t.Fatal("second registration failed",w.Body.String())}
	session=totpResponseCookie(w,"session_token")
	state,err=database.GetTotp(user.Id)
	if err!=nil||len(state.Passkeys)!=2 {t.Fatal("second credential not persisted",err)}
	if w=pkCall(t,mutate,"/account/security/passkey/delete",map[string]any{"id":state.Passkeys[0].ID,"password":password},session);w.Code!=http.StatusUnauthorized {t.Fatal("removal bypassed TOTP")}
	if w=pkCall(t,mutate,"/account/security/passkey/rename",map[string]any{"id":state.Passkeys[0].ID,"name":"Renamed"},session);w.Code!=http.StatusOK {t.Fatal("rename failed",w.Body.String())}
	opts,challenge=startLogin()
	body:=authenticator.assertion(t,opts,passkeyTestOrigin,passkeyTestRPID,5,false)
	w=pkCall(t,mutate,"/account/security/passkey/delete",map[string]any{"id":state.Passkeys[0].ID,"password":password,"code":recovery[0]},session)
	if w.Code!=http.StatusOK {t.Fatal("authorized revocation failed",w.Body.String())}
	state,err=database.GetTotp(user.Id)
	if err!=nil||!state.Enabled()||len(state.Passkeys)!=1||state.Passkeys[0].Name!="Second device" {t.Fatal("removal did not preserve TOTP and other credentials",err)}
	if w=pkCall(t,finishPasskeyLogin,loginFinish,body,challenge);w.Code==http.StatusOK {t.Fatal("revoked credential accepted")}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,session),false,0);ok {t.Fatal("revocation left an active session")}
	opts,challenge=startLogin()
	w=pkCall(t,finishPasskeyLogin,loginFinish,second.assertion(t,opts,passkeyTestOrigin,passkeyTestRPID,5,false),challenge)
	if w.Code!=http.StatusOK {t.Fatal("second credential no longer usable",w.Body.String())}
	targetSession:=totpResponseCookie(w,"session_token")
	database.SaveUser(models.User{Name:"passkey-admin-test",Password:configuration.HashPassword(password,false,""),UserLevel:models.UserLevelAdmin,Permissions:models.UserPermissionAll},true)
	admin,ok:=database.GetUserByName("passkey-admin-test")
	if !ok {t.Fatal("missing admin account")}
	t.Cleanup(func(){totp.RevokeAccess(admin.Id);database.DeleteUser(admin.Id)})
	adminRecorder:=httptest.NewRecorder()
	sessionmanager.CreateSessionForGeneration(adminRecorder,admin.Id,"")
	adminSession:=totpResponseCookie(adminRecorder,"session_token")
	resetFields:=map[string]any{"target":user.Id,"password":password}
	if w=pkCall(t,mutate,"/account/security/passkey/reset",resetFields,targetSession);w.Code==http.StatusOK {t.Fatal("self reset accepted")}
	if w=pkCall(t,mutate,"/account/security/passkey/reset",resetFields,adminSession);w.Code!=http.StatusOK {t.Fatal("admin reset failed",w.Body.String())}
	state,err=database.GetTotp(user.Id)
	if err!=nil||len(state.Passkeys)!=0||!state.Enabled() {t.Fatal("admin reset lost TOTP",err)}
	if _,ok:=sessionmanager.IsValidSession(httptest.NewRecorder(),pkRequest(t,"/admin",nil,targetSession),false,0);ok {t.Fatal("admin reset left active session")}
}
