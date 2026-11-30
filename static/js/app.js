const appFeedback = () => document.getElementById("app-feedback");

// appFeedback returns the main feedback container element.
function updateNavigation(path) {
	const section = path.split("/")[2];
	document.querySelectorAll(".app-switch[hx-get]").forEach((button) => {
		button.classList.toggle("active", button.getAttribute("hx-get").startsWith(`/ui/${section}/`));
	});
	document.querySelectorAll(".menu-item").forEach((menuItem) => {
		menuItem.classList.toggle("active", menuItem.getAttribute("hx-get") === path);
	});
}

// updateNavigation updates the active state of navigation buttons and menu items based on the current path.
// It takes the current path and toggles the "active" class on the corresponding navigation elements.
document.addEventListener("htmx:after:request", (event) => {
	const ctx = event.detail.ctx;
	const feedback = ctx.hx.retarget;
	if (feedback?.endsWith("-dialog-feedback") && !document.querySelector(feedback)?.closest("dialog[open]")) {
		ctx.hx.retarget = "#app-feedback";
	}
});

// Update navigation after a successful swap.
// This ensures that the navigation reflects the current section and active menu item.
document.addEventListener("htmx:after:swap", (event) => {
	const ctx = event.detail.ctx;
	const target = ctx.target;
	const mainSwap = target === "#content" || target === "#workspace" || target?.matches?.("#content, #workspace");
	if (ctx.response?.status >= 400 || !mainSwap) {
		return;
	}

	appFeedback()?.replaceChildren();
	updateNavigation(new URL(ctx.response?.raw?.url || ctx.request.action, document.baseURI).pathname);
});

// Handle global HTMX errors and display appropriate feedback messages.
document.addEventListener("htmx:error", (event) => {
	const { ctx, error } = event.detail;
	if (!ctx?.sourceElement?.isConnected || typeof ctx.text === "string") {
		return;
	}

	const timedOut = error.name === "AbortError";
	if (!timedOut && error.name !== "TypeError") {
		return;
	}
	if (timedOut && ctx.request.headers["HX-History-Restore-Request"]) {
		const url = new URL(ctx.request.action, document.baseURI);
		if (url.pathname + url.search !== location.pathname + location.search) {
			return;
		}
	}

	const dialog = ctx.sourceElement.closest("dialog[open]");
	const feedback = dialog?.querySelector(".dialog-feedback") || appFeedback();
	const kind = timedOut ? "timeout" : "unreachable";
	const action = ["GET", "HEAD"].includes(ctx.request.method) ? "read" : "write";
	const template = document.getElementById(`app-${kind}-${action}`);
	if (template) {
		feedback?.replaceChildren(template.content.cloneNode(true));
	}
});

async function handleCopyCommand(event) {
	const group = event.currentTarget;
	const commandOption = event.target.closest("[data-copy-command-option]");
	if (commandOption) {
		const options = commandOption.closest("[popover]");
		for (const option of options.querySelectorAll("[data-copy-command-option]")) {
			option.setAttribute("aria-pressed", String(option === commandOption));
		}
		group.querySelector("input").value = commandOption.value;
		group.querySelector("[data-copy-command-label]").textContent = "Copy as " + commandOption.value;
		options.hidePopover();
		group.querySelector("[popovertarget]").focus();
		return;
	}

	// Writing to the clipboard requires the browser's Clipboard API.
	const copyCommandButton = event.target.closest("[data-copy-command]");
	if (copyCommandButton) {
		const option = group.querySelector('[data-copy-command-option][aria-pressed="true"]');
		let status = "Copied ";
		try {
			await navigator.clipboard.writeText(option.dataset.copyCommandOption);
		} catch {
			status = "Could not copy ";
		}
		if (option.getAttribute("aria-pressed") === "true") {
			group.querySelector("[data-copy-command-label]").textContent = status + option.value;
		}
	}
}

// Handle clicks for opening and closing dialogs.
document.body.addEventListener("click", (event) => {
	const openObjectsDialog = event.target.closest("[data-open-objects-dialog]");
	if (openObjectsDialog) {
		event.preventDefault();
		document.querySelector(openObjectsDialog.dataset.dialog)?.showModal();
		return;
	}

	const closeObjectsDialog = event.target.closest("[data-close-objects-dialog]");
	if (closeObjectsDialog) {
		closeObjectsDialog.closest("dialog")?.close();
		return;
	}

	const objectsDialog = event.target.closest("dialog[id^=\"objects-\"]");
	if (objectsDialog && event.target === objectsDialog) {
		objectsDialog.close();
		return;
	}

	const openDeleteDirectory = event.target.closest("[data-open-delete-directory]");
	if (openDeleteDirectory) {
		document.querySelector(openDeleteDirectory.dataset.dialog)?.showModal();
		return;
	}

	const closeDeleteDirectory = event.target.closest("[data-close-delete-directory]");
	if (closeDeleteDirectory) {
		closeDeleteDirectory.closest("dialog")?.close();
		return;
	}

	const deleteDirectoryDialog = event.target.closest("[data-delete-directory-dialog]");
	if (deleteDirectoryDialog && event.target === deleteDirectoryDialog) {
		deleteDirectoryDialog.close();
	}
});
