(() => {
    const form = document.getElementById("appearance-form");
    if (!form) return;
    const field = name => document.getElementById("theme-" + name);
    const root = document.documentElement;
    const preset = field("preset");
    const file = field("image-file");
    const image = field("image");
    let previewURL = "";
    const luminance = color => {
        const rgb = color.slice(1).match(/../g).map(value => {
            const c = parseInt(value, 16) / 255;
            return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
        });
        return .2126 * rgb[0] + .7152 * rgb[1] + .0722 * rgb[2];
    };
    const contrast = (a, b) => (Math.max(a, b) + .05) / (Math.min(a, b) + .05);
    const prop = (name, value) => root.style.setProperty("--gokapi-" + name, value);
    function preview() {
        const bg = field("background").value;
        const surface = field("surface").value;
        const accent = field("accent").value;
        const overlay = field("overlay").value;
        const size = field("size").value;
        const position = field("position").value;
        const isDefault = bg === "#212529" && surface === "#212529" &&
            accent === "#0d6efd" && image.value === "default" &&
            size === "cover" && position === "center" && overlay === "0";
        if (isDefault) delete root.dataset.gokapiTheme;
        else root.dataset.gokapiTheme = "custom";
        prop("background", bg);
        prop("surface", surface);
        prop("accent", accent);
        const lum = luminance(accent);
        const darkText = contrast(lum, 0) > contrast(lum, 1);
        prop("accent-text", darkText ? "#000000" : "#ffffff");
        prop("accent-hover-mix", darkText ? "#ffffff" : "#000000");
        prop("accent-link", contrast(lum, luminance(surface)) >= 4.5 ? accent : "#ffffff");
        prop("overlay", (image.value === "none" ? "0" : overlay) + "%");
        prop("background-size", size);
        prop("background-position", position);
        field("overlay-value").textContent = overlay + "%";
        file.disabled = image.value !== "upload";
        file.required = image.value === "upload";
        if (previewURL) URL.revokeObjectURL(previewURL);
        previewURL = "";
        let url = "";
        if (image.value === "upload" && file.files[0]) {
            previewURL = URL.createObjectURL(file.files[0]);
            url = previewURL;
        } else if (image.value !== "none" && image.value !== "upload") {
            url = new URL("./theme/background/" + encodeURIComponent(image.value), document.baseURI).href;
        }
        prop("background-image", url ? 'url("' + url + '")' : "none");
        const meta = document.querySelector('meta[name="theme-color"]');
        if (meta) meta.content = bg;
        let error = "";
        if (contrast(luminance(bg), 1) < 4.5 || contrast(luminance(surface), 1) < 4.5) {
            error = "Choose darker background and surface colors for sufficient contrast.";
        } else if (image.value === "upload" && file.files[0]?.size > 5 * 1024 * 1024) {
            error = "The background must be at most 5 MiB.";
        }
        field("validation").textContent = error;
        field("save").disabled = !!error;
    }
    preset.addEventListener("change", () => {
        const selected = preset.selectedOptions[0].dataset;
        for (const name of ["background", "surface", "accent", "image", "overlay"]) {
            field(name).value = selected[name];
        }
        field("size").value = "cover";
        field("position").value = "center";
        file.value = "";
        preview();
    });
    image.addEventListener("change", () => {
        if (image.value !== "upload") file.value = "";
        else if (Number(field("overlay").value) < 45) field("overlay").value = "45";
        preview();
    });
    form.querySelector('button[value="reset"]').addEventListener("click", () => {
        file.value = "";
        file.disabled = true;
    });
    form.addEventListener("input", preview);
    form.addEventListener("change", preview);
    preview();
})();
