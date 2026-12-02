// jsdom has no modal dialog API. Model the parts components rely on: showModal
// opens the dialog and close() closes it.
if (typeof HTMLDialogElement !== 'undefined') {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) { this.setAttribute('open', '') }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) { this.removeAttribute('open') }
}
// jsdom does not scroll; the router's scrollBehavior calls scrollTo on navigation.
if (typeof window !== 'undefined') window.scrollTo = () => {}
