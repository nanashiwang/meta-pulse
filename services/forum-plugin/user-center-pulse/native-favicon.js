// Synced by export-brand.cjs. A new filename also bypasses caches that ignore queries.
export const METAR_FAVICON = '/metar-assets/metar-m-782d111d87c0.ico';
const TOUCH_ICON = METAR_FAVICON.replace(/\.ico$/, '.png');

function setIcon(link, rel, href, type) {
  // Helmet can leave a size, dark-mode filter or mask color from another image.
  for (const name of ['sizes', 'media', 'color']) {
    if (link.hasAttribute(name)) link.removeAttribute(name);
  }
  if (link.rel !== rel) link.rel = rel;
  if (link.getAttribute('type') !== type) link.setAttribute('type', type);
  if (link.getAttribute('href') !== href) link.setAttribute('href', href);
}

export function installNativeFavicon(host = window) {
  const { head } = host.document;
  if (host.__metarNativeFavicon || !head) return;
  host.__metarNativeFavicon = true;

  const normalize = () => {
    let icon, touch;
    for (const link of head.querySelectorAll('link[rel]')) {
      const rel = link.rel.toLowerCase().split(/\s+/);
      if (rel.includes('icon')) {
        if (icon) link.remove();
        else icon = link;
      } else if (rel.includes('apple-touch-icon') || rel.includes('apple-touch-icon-precomposed')) {
        if (touch) link.remove();
        else touch = link;
      } else if (rel.includes('mask-icon')) {
        // A monochrome pinned-tab mask cannot represent the original blue M.
        link.remove();
      }
    }
    // Login/admin may have no initial icon. Publish a complete link in one step.
    const primary = icon || host.document.createElement('link');
    setIcon(primary, 'icon', METAR_FAVICON, 'image/x-icon');
    if (!icon) head.append(primary);
    if (touch) setIcon(touch, 'apple-touch-icon', TOUCH_ICON, 'image/png');
  };

  normalize();
  // Observe only the head; idempotent writes settle after Helmet/SPA navigation.
  new host.MutationObserver(normalize).observe(head, {
    childList: true, subtree: true, attributes: true,
    attributeFilter: ['href', 'rel', 'type', 'sizes', 'media', 'color'],
  });
}
