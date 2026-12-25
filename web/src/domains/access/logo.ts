/** Turns a chosen picture into what is stored: SVG as it is, anything else as a PNG of at most 480 pixels. */
export async function logoFile(file: File) {
  if (file.type === 'image/svg+xml') { const text = await file.text(); return 'data:image/svg+xml;base64,' + btoa(String.fromCharCode(...new TextEncoder().encode(text))); }
  const b = await createImageBitmap(file); const s = Math.min(1, 480 / Math.max(b.width, b.height)); const c = Object.assign(document.createElement('canvas'), { width: Math.round(b.width * s), height: Math.round(b.height * s) }); c.getContext('2d')!.drawImage(b, 0, 0, c.width, c.height); return c.toDataURL('image/png');
}
