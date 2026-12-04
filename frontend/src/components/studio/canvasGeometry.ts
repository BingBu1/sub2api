// Adapted from basketikun/infinite-canvas
// packages/workbench/src/lib/canvas/canvas-node-geometry.ts at a848b4694c81409992bff6950a188a8c97ec6e1b.
// Copyright (c) 2026 basketikun. MIT, see LICENSES/infinite-canvas-MIT.txt.

type Point = { x: number; y: number }
type Size = { width: number; height: number }
type CanvasNode = Size & { position: Point }

export function connectionTargetAnchor(node: CanvasNode, handle: 'source' | 'target') {
  return {
    x: handle === 'source' ? node.position.x : node.position.x + node.width,
    y: node.position.y + node.height / 2
  }
}

export function focusViewportForNode(node: CanvasNode, size: Size) {
  const centerX = node.position.x + node.width / 2
  const centerY = node.position.y + node.height / 2
  const scale = Math.min(Math.max(Math.min((size.width * 0.6) / node.width, (size.height * 0.6) / node.height), 0.2), 1)
  return { x: size.width / 2 - centerX * scale, y: size.height / 2 - centerY * scale, scale }
}
