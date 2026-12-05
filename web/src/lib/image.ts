// A container whose image was removed or rebuilt under the same tag is
// reported by Docker with a bare image ID ("sha256:<64 hex>") instead of a
// name. Show it short; the full value stays available as a tooltip.
const BARE_ID = /^(sha256:)?[0-9a-f]{64}$/

export function isBareImageId(image: string): boolean {
  return BARE_ID.test(image)
}

/** Short, human form of an image reference for tables and lists. */
export function displayImage(image: string): string {
  if (isBareImageId(image)) return `sha256:${image.replace(/^sha256:/, '').slice(0, 12)}…`
  return image
}

/** Splits an image reference into a short name and tag for display. */
export function imageTag(image: string): { name: string; tag: string } {
  if (isBareImageId(image)) return { name: 'sha256', tag: `${image.replace(/^sha256:/, '').slice(0, 12)}…` }
  const atIdx = image.lastIndexOf('@')
  if (atIdx !== -1) {
    const name = image.slice(0, atIdx)
    return { name: name.split('/').pop() ?? name, tag: image.slice(atIdx, atIdx + 16) + '…' }
  }
  const colonIdx = image.lastIndexOf(':')
  // A colon before the last "/" is a registry port (registry:5000/app), not a tag.
  if (colonIdx !== -1 && colonIdx > image.lastIndexOf('/')) {
    return { name: image.slice(0, colonIdx).split('/').pop() ?? image, tag: image.slice(colonIdx + 1) }
  }
  return { name: image.split('/').pop() ?? image, tag: 'latest' }
}
