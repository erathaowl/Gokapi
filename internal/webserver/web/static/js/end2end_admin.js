function displayError(err) {
    document.getElementById("errordiv").style.display = "block";
    const errorMessageEl = document.getElementById("errormessage");

    errorMessageEl.innerText = "";
    const bold = document.createElement("b");
    bold.innerText = "Error: ";
    const message = document.createTextNode(err.toString().replace(/^Error:/gi, ""));

    errorMessageEl.appendChild(bold);
    errorMessageEl.appendChild(message);

    console.error('Caught exception', err);
}

function e2eeStorageKey() {
    return "gokapi:e2e:" + window.gokapiUserId;
}

async function validateE2EKey(key) {
    const err = GokapiE2ESetCipher(key);
    if (err !== null) throw err;
    await apiE2eMutexLockUnlock(false);
    try {
        const data = await apiE2eGet();
        const parseError = GokapiE2EInfoParse(data);
        if (parseError !== null) throw parseError;
    } finally {
        await apiE2eMutexLockUnlock(true);
    }
}

function enableEncryptedUploader() {
    if (!dropzoneObject) return;
    dropzoneObject.enable();
    document.getElementById("pasteClipboardButton").disabled = false;
    document.getElementById("uploadBoxTitle").innerText = "Drag & drop files here";
    document.getElementById("uploadBoxSubtitle").innerText = "or paste or click to upload with end-to-end encryption";
}

function showE2EEUnlock() {
    const link = document.getElementById("e2ee-unlock");
    if (link) link.hidden = false;
}

function checkIfE2EKeyIsSet() {
    const currentKey = localStorage.getItem(e2eeStorageKey());
    const legacyKey = localStorage.getItem("e2ekey");
    const key = currentKey || legacyKey;
    if (!key) {
        if (isE2EEnabled) window.location = './e2eSetup';
        else showE2EEUnlock();
        return;
    }
    loadWasm(async function() {
        try {
            await validateE2EKey(key);
            localStorage.setItem(e2eeStorageKey(), key);
            if (!currentKey && legacyKey === key) localStorage.removeItem("e2ekey");
            e2eeReady = true;
            GokapiE2EDecryptMenu();
            if (isE2EEnabled) enableEncryptedUploader();
        } catch (err) {
            e2eeReady = false;
            displayError(err);
            showE2EEUnlock();
        }
    });
}

async function getE2EInfo() {
    if (!e2eeReady) return;
    try {
        await validateE2EKey(localStorage.getItem(e2eeStorageKey()));
        GokapiE2EDecryptMenu();
    } catch (err) {
        displayError(err);
    }
}

function storeE2EInfo(data) {
    apiE2eStore(data).catch(displayError);
}

function loadWasm(func) {
    const go = new Go(); // Defined in wasm_exec.js
    const WASM_URL = 'e2e.wasm?v=1';

    var wasm;

    try {
        if ('instantiateStreaming' in WebAssembly) {
            WebAssembly.instantiateStreaming(fetch(WASM_URL), go.importObject).then(function(obj) {
                wasm = obj.instance;
                go.run(wasm);
                func();
            }).catch(displayError)
        } else {
            fetch(WASM_URL).then(resp =>
                resp.arrayBuffer()
            ).then(bytes =>
                WebAssembly.instantiate(bytes, go.importObject).then(function(obj) {
                    wasm = obj.instance;
                    go.run(wasm);
                    func();
                }).catch(displayError)
            ).catch(displayError)
        }
    } catch (err) {
        displayError(err);
    }
}


function urlencodeFormData(fd) {
    let s = '';

    function encode(s) {
        return encodeURIComponent(s).replace(/%20/g, '+');
    }
    for (var pair of fd.entries()) {
        if (typeof pair[1] == 'string') {
            s += (s ? '&' : '') + encode(pair[0]) + '=' + encode(pair[1]);
        }
    }
    return s;
}


function setE2eUpload() {
    dropzoneObject.uploadFiles = function(files) {
        this._transformFiles(files, (transformedFiles) => {

            let transformedFile = transformedFiles[0];
            files[0].upload.chunked = true;
            files[0].isEndToEndEncrypted = true;

            let filename = files[0].upload.filename;
            let plainTextSize = transformedFile.size;
            let bytesSent = 0;

            let encryptedSize = GokapiE2EEncryptNew(files[0].upload.uuid, plainTextSize, filename);
            if (encryptedSize instanceof Error) {
                dropzoneUploadError(files[0], encryptedSize);
                return;
            }

            files[0].upload.totalChunkCount = Math.ceil(
                encryptedSize / this.options.chunkSize
            );

            files[0].sizeEncrypted = encryptedSize;
            let file = files[0];

            let bytesReadPlaintext = 0;
            let bytesSendEncrypted = 0;

            let finishedReading = false;
            let chunkIndex = 0;

            uploadChunk(file, 0, encryptedSize, plainTextSize, dropzoneObject.options.chunkSize, 0);

        });
    }
}


function decryptFileEntries(fileMap) {
    for (const [id, entry] of Object.entries(fileMap)) {
        const cell = document.getElementById("cell-name-" + id);
        const link = document.getElementById("url-href-" + id);
        if (!cell || !link) continue;
        cell.textContent = entry[0];
        // Keep the filename and key in the URL fragment, which is not sent to the server.
        const url = link.getAttribute("href").split("#")[0] + "#" + entry[1];
        link.setAttribute("href", url);
        const copy = document.getElementById("url-button-" + id);
        if (copy) copy.dataset.clipboardText = url;
        const row = document.getElementById("row-" + id);
        if (row) row.querySelectorAll("[data-e2ee-share]").forEach(button => button.disabled = false);
        const qr = document.getElementById("qrcode-" + id);
        if (qr) qr.onclick = () => showQrCode(url);
        const email = document.getElementById("email-" + id);
        if (email) email.href = "mailto:?body=" + encodeURIComponent(url);
    }
}

async function uploadChunk(file, chunkIndex, encryptedTotalSize, plainTextSize, chunkSize, bytesWritten) {
    let isLastChunk = false;
    let bytesReadPlaintext = chunkIndex * chunkSize;
    let readEnd = bytesReadPlaintext + chunkSize;

    if (chunkIndex === file.upload.totalChunkCount - 1) {
        isLastChunk = true;
        readEnd = plainTextSize;
    }


    let dataBlock = file.webkitSlice ?
        file.webkitSlice(bytesReadPlaintext, readEnd) :
        file.slice(bytesReadPlaintext, readEnd);

    let data = await dataBlock.arrayBuffer();

    let dataEnc = await GokapiE2EUploadChunk(file.upload.uuid, data.byteLength, isLastChunk, new Uint8Array(data));
    if (dataEnc instanceof Error) {
        dropzoneUploadError(file, dataEnc);
        return;
    }
    let err = await postChunk(file.upload.uuid, bytesWritten, encryptedTotalSize, dataEnc, file);
    if (err !== null) {
        file.accepted = false;
        dropzoneObject._errorProcessing([file], err);
        return;
    }
    bytesWritten = bytesWritten + dataEnc.byteLength;
    data = null;
    dataEnc = null;
    dataBlock = null;

    if (!isLastChunk) {
        await uploadChunk(file, chunkIndex + 1, encryptedTotalSize, plainTextSize, chunkSize, bytesWritten)
    } else {
        file.status = Dropzone.SUCCESS;
        dropzoneObject.emit("success", file, 'success', null);
        dropzoneObject.emit("complete", file);
        dropzoneObject.processQueue();

        dropzoneObject.options.chunksUploaded(file, () => {});
    }
}

async function postChunk(uuid, bytesWritten, encSize, data, file) {
    return new Promise(resolve => {
        let formData = new FormData();
        formData.append("dztotalfilesize", encSize)
        formData.append("dzchunkbyteoffset", bytesWritten)
        formData.append("dzuuid", uuid)
        formData.append("file", new Blob([data]), "encrypted.file");

        let xhr = new XMLHttpRequest();
        xhr.open("POST", "./uploadChunk");
        xhr.setRequestHeader("X-Gokapi-User", String(window.gokapiUserId));
        xhr.setRequestHeader("X-Gokapi-E2EE", "true");

        let progressObj = xhr.upload != null ? xhr.upload : xhr;
        progressObj.onprogress = (event) => {
            try {
                dropzoneObject.emit("uploadprogress", file, (100 * (event.loaded + bytesWritten)) / encSize, event.loaded + bytesWritten);
            } catch (e) {
                console.log(e);
            }
        }
        xhr.onreadystatechange = function() {
            if (this.readyState == 4) {
                if (this.status == 200) {
                    resolve(null);
                } else {
                    console.log(xhr.responseText);
                    resolve(xhr.responseText);
                }
            }
        };
        xhr.send(formData);
    });
}
