// portal moves an element to the end of <body>, so a popup is not clipped
// by a scrolling ancestor or painted under a later stacking context.
export function portal(node: HTMLElement) {
  document.body.appendChild(node);
  return {
    destroy() {
      node.remove();
    },
  };
}
