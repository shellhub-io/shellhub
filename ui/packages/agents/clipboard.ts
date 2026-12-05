/**
 * Whether this browser can copy a page's Markdown. It needs navigator.clipboard.write and
 * ClipboardItem, which a page served over plain http from a LAN address does not get.
 */
export const canCopyMarkdown = (): boolean =>
  typeof navigator !== "undefined" &&
  typeof navigator.clipboard?.write === "function" &&
  typeof ClipboardItem !== "undefined";

/**
 * Copies the Markdown at `href` to the clipboard. The write is handed a promise of the text rather
 * than awaiting the fetch first: Safari drops the click's user activation across an await and
 * rejects the write. Rejects when the fetch fails, the server answers with an error status, or the
 * browser refuses the write.
 */
export const copyMarkdown = (href: string): Promise<void> => {
  const markdown = fetch(href).then(async (response) => {
    if (!response.ok)
      throw new Error(`${response.status} ${response.statusText}`);
    return new Blob([await response.text()], { type: "text/plain" });
  });
  return navigator.clipboard.write([
    new ClipboardItem({ "text/plain": markdown }),
  ]);
};
