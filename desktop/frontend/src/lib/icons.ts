import './assets/material-icons.css';
/** Material Symbols Rounded, Apache 2.0; vendored SVGs are pinned in assets/material-icons.json. */
export function installMaterialIcons(root: Document = document): () => void {
 const update = (element: Element) => { if (!element.matches('.material-symbols-rounded')) return; const name = element.textContent?.trim() ?? ''; if (element.getAttribute('data-icon') !== name) element.setAttribute('data-icon', name); element.setAttribute('aria-hidden', 'true'); };
 const scan = (node: Node) => { if (node instanceof Element) { update(node); node.querySelectorAll('.material-symbols-rounded').forEach(update); } else if (node.parentElement) update(node.parentElement); };
 root.querySelectorAll('.material-symbols-rounded').forEach(update);
 const observer = new MutationObserver(records => { for (const record of records) { scan(record.target); record.addedNodes.forEach(scan); } });
 observer.observe(root, { childList: true, characterData: true, subtree: true });
 return () => observer.disconnect();
}
