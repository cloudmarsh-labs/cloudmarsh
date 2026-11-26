import {
  ARCH_LINKS,
  ARCH_NODES,
  ARCH_STAGES,
  type ArchLink,
  type ArchNode,
  type ArchStage,
} from './architecture-model';

export interface ArchHandle {
  dispose(): void;
  resetView(): void;
  setSelected(nodeId?: string | null): void;
  zoomBy(factor: number): void;
}

export interface ArchRenderOptions {
  onError?: () => void;
  onHover?: (nodeId: string | null, clientX: number, clientY: number) => void;
  onSelect?: (nodeId: string | null) => void;
  selectedId?: string | null;
}

interface Palette {
  accentEmissive: number;
  ground: number;
  groundOpacity: number;
  haloOpacity: number;
  labelBg: string;
  labelBorder: string;
  labelInk: string;
  labelMuted: string;
  linkOpacity: number;
  nodeBody: number;
  nodeBodyEmissive: number;
  platformOpacity: number;
  shadowOpacity: number;
}

const PALETTES: Record<'dark' | 'light', Palette> = {
  dark: {
    accentEmissive: 0.4,
    ground: 0x334155,
    groundOpacity: 0.22,
    haloOpacity: 0.26,
    labelBg: 'rgba(10,17,31,0.94)',
    labelBorder: 'rgba(148,163,184,0.35)',
    labelInk: '#f1f5ff',
    labelMuted: '#a7b6d0',
    linkOpacity: 0.62,
    nodeBody: 0x162238,
    nodeBodyEmissive: 0.1,
    platformOpacity: 0.96,
    shadowOpacity: 0.36,
  },
  light: {
    accentEmissive: 0.16,
    ground: 0x64748b,
    groundOpacity: 0.14,
    haloOpacity: 0.15,
    labelBg: 'rgba(255,255,255,0.96)',
    labelBorder: 'rgba(100,116,139,0.28)',
    labelInk: '#0f172a',
    labelMuted: '#475569',
    linkOpacity: 0.46,
    nodeBody: 0xffffff,
    nodeBodyEmissive: 0.035,
    platformOpacity: 0.95,
    shadowOpacity: 0.16,
  },
};

const COMPACT_WIDTH = 720;
const HOME_WIDE = { pitch: 0.3, yaw: -0.15 };
const HOME_COMPACT = { pitch: 0.2, yaw: -0.1 };
const FOV = 30;
const PLATFORM_DEPTH_WIDE = 3;
const PLATFORM_DEPTH_COMPACT = 2.5;
const WIDE_LABEL = { h: 0.78, offsetY: -0.86, w: 2.7 };
const COMPACT_LABEL = { h: 0.9, offsetY: -0.86, w: 2.25 };
const WIDE_HEADER_Y = 3.75;
const WIDE_HEADER = { h: 0.92, w: 3.45 };
const COMPACT_HEADER = { h: 0.75, w: 2.7 };
const COMPACT_HEADER_OFFSET = -1.85;

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function hexCss(hex: number) {
  return `#${hex.toString(16).padStart(6, '0')}`;
}

function mixHex(from: number, to: number, amount: number) {
  const a = { b: from & 0xff, g: (from >> 8) & 0xff, r: (from >> 16) & 0xff };
  const b = { b: to & 0xff, g: (to >> 8) & 0xff, r: (to >> 16) & 0xff };
  const mix = (x: number, y: number) => Math.round(x + (y - x) * amount);
  return (mix(a.r, b.r) << 16) | (mix(a.g, b.g) << 8) | mix(a.b, b.b);
}

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  const radius = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  ctx.moveTo(x + radius, y);
  ctx.lineTo(x + w - radius, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + radius);
  ctx.lineTo(x + w, y + h - radius);
  ctx.quadraticCurveTo(x + w, y + h, x + w - radius, y + h);
  ctx.lineTo(x + radius, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - radius);
  ctx.lineTo(x, y + radius);
  ctx.quadraticCurveTo(x, y, x + radius, y);
  ctx.closePath();
}

function fitCanvasText(
  ctx: CanvasRenderingContext2D,
  text: string,
  maxWidth: number,
) {
  if (ctx.measureText(text).width <= maxWidth) return text;
  let low = 0;
  let high = text.length;
  while (low < high) {
    const mid = Math.ceil((low + high) / 2);
    const candidate = `${text.slice(0, mid)}…`;
    if (ctx.measureText(candidate).width <= maxWidth) low = mid;
    else high = mid - 1;
  }
  return `${text.slice(0, Math.max(1, low))}…`;
}

interface NodeLayout {
  labelH: number;
  labelW: number;
  labelX: number;
  labelY: number;
  labelZ: number;
  node: ArchNode;
  phase: number;
  x: number;
  y: number;
  z: number;
}

interface StageLayout {
  stage: ArchStage;
  headerH: number;
  headerW: number;
  headerY: number;
  platformDepth: number;
  platformY: number;
  width: number;
  x: number;
}

interface NodeMaterialEntry {
  baseEmissive: number;
  baseOpacity: number;
  mat: any;
}

interface NodeVisual {
  accentMats: Array<{ base: number; mat: any }>;
  bodyMat: any;
  bob: any;
  haloMat: any;
  haloOpacity: number;
  labelMat: any;
  materials: NodeMaterialEntry[];
  node: ArchNode;
  phase: number;
  ring: any;
  root: any;
  spinner: any;
}

interface PacketVisual {
  mat: any;
  offset: number;
  size: number;
  sprite: any;
  staticPhase: number;
}

interface LinkVisual {
  arrowBase: number;
  arrowMat: any;
  baseOpacity: number;
  curve: any;
  dimFactor: number;
  duration: number;
  from: string;
  packets: PacketVisual[];
  to: string;
  tubeMat: any;
}

export function renderArchitecture(
  THREE: any,
  host: HTMLElement,
  options: ArchRenderOptions = {},
): ArchHandle {
  let renderer: any;
  try {
    renderer = new THREE.WebGLRenderer({ alpha: true, antialias: true });
  } catch (error) {
    throw error;
  }
  renderer.setClearColor(0x000000, 0);
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.domElement.setAttribute('aria-hidden', 'true');
  renderer.domElement.style.cssText =
    'display:block;width:100%;height:100%;pointer-events:none';
  host.appendChild(renderer.domElement);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(FOV, 1, 0.1, 260);
  scene.add(new THREE.HemisphereLight(0xffffff, 0x64748b, 2.2));
  const keyLight = new THREE.DirectionalLight(0xffffff, 2.1);
  keyLight.position.set(-10, 16, 14);
  scene.add(keyLight);
  const fillLight = new THREE.DirectionalLight(0xbfdbfe, 0.75);
  fillLight.position.set(12, 4, 10);
  scene.add(fillLight);
  const rimLight = new THREE.DirectionalLight(0x99f6e4, 0.55);
  rimLight.position.set(0, -8, -10);
  scene.add(rimLight);

  let themeName: 'dark' | 'light' =
    host.dataset.colorScheme === 'dark' ? 'dark' : 'light';
  let palette = PALETTES[themeName];

  function makeRadialTexture(inner: string, outer: string) {
    const canvas = document.createElement('canvas');
    canvas.width = 128;
    canvas.height = 128;
    const ctx = canvas.getContext('2d');
    if (ctx) {
      const gradient = ctx.createRadialGradient(64, 64, 0, 64, 64, 64);
      gradient.addColorStop(0, inner);
      gradient.addColorStop(0.45, inner);
      gradient.addColorStop(1, outer);
      ctx.fillStyle = gradient;
      ctx.fillRect(0, 0, 128, 128);
    }
    const texture = new THREE.CanvasTexture(canvas);
    texture.colorSpace = THREE.SRGBColorSpace;
    return texture;
  }

  // White radial texture tinted by material.color for halos and flow packets.
  const glowTexture = makeRadialTexture(
    'rgba(255,255,255,1)',
    'rgba(255,255,255,0)',
  );
  // Soft neutral shadow ellipse below each stage island.
  const shadowTexture = makeRadialTexture(
    'rgba(15,23,42,0.55)',
    'rgba(15,23,42,0)',
  );

  let content: any;
  let ownedGeometries: any[] = [];
  let ownedMaterials: any[] = [];
  let ownedTextures: any[] = [];
  let nodeLayouts: NodeLayout[] = [];
  let stageLayouts: StageLayout[] = [];
  const nodeVisuals = new Map<string, NodeVisual>();
  let linkVisuals: LinkVisual[] = [];
  let hitTargets: any[] = [];
  let bounds = { maxX: 8, maxY: 8, minX: -8, minY: -8, z: 2 };
  let compact = host.clientWidth > 0 && host.clientWidth < COMPACT_WIDTH;
  let view = { ...HOME_WIDE };
  let homeView = { ...HOME_WIDE };
  let zoom = 1;
  let homeDist = 34;
  const fitTarget = new THREE.Vector3();
  let elapsed = 0;
  let frame = 0;
  let lastTime = 0;
  let inView = true;
  let disposed = false;
  let selectedId: string | null = options.selectedId ?? null;
  let hoveredId: string | null = null;
  const neighbours = new Map<string, Set<string>>();
  for (const link of ARCH_LINKS) {
    if (!neighbours.has(link.from)) neighbours.set(link.from, new Set());
    if (!neighbours.has(link.to)) neighbours.set(link.to, new Set());
    neighbours.get(link.from)!.add(link.to);
    neighbours.get(link.to)!.add(link.from);
  }

  let activePointer:
    | {
        id: number;
        moved: boolean;
        startX: number;
        startY: number;
        x: number;
        y: number;
      }
    | undefined;
  const touchPointers = new Map<number, { x: number; y: number }>();
  let pinchStartDistance = 0;
  let pinchStartZoom = 1;
  let pinchActive = false;
  const raycaster = new THREE.Raycaster();
  const pointerNdc = new THREE.Vector2();
  const motion = window.matchMedia('(prefers-reduced-motion: reduce)');

  function trackGeometry<T>(geometry: T): T {
    ownedGeometries.push(geometry);
    return geometry;
  }

  function trackMaterial<T>(material: T): T {
    ownedMaterials.push(material);
    return material;
  }

  function roundedShapeGeometry(
    width: number,
    height: number,
    depth: number,
    radius: number,
    bevel = 0.035,
  ) {
    const shape = new THREE.Shape();
    const x = -width / 2;
    const y = -height / 2;
    const r = Math.min(radius, width / 2, height / 2);
    shape.moveTo(x + r, y);
    shape.lineTo(x + width - r, y);
    shape.quadraticCurveTo(x + width, y, x + width, y + r);
    shape.lineTo(x + width, y + height - r);
    shape.quadraticCurveTo(x + width, y + height, x + width - r, y + height);
    shape.lineTo(x + r, y + height);
    shape.quadraticCurveTo(x, y + height, x, y + height - r);
    shape.lineTo(x, y + r);
    shape.quadraticCurveTo(x, y, x + r, y);
    return trackGeometry(
      new THREE.ExtrudeGeometry(shape, {
        bevelEnabled: bevel > 0,
        bevelSegments: 2,
        bevelSize: bevel,
        bevelThickness: bevel,
        curveSegments: 8,
        depth: Math.max(0.02, depth),
        steps: 1,
      }).center(),
    );
  }

  function makeStageLabel(stage: ArchStage) {
    const canvas = document.createElement('canvas');
    canvas.width = 660;
    canvas.height = 176;
    const ctx = canvas.getContext('2d');
    if (ctx) {
      ctx.clearRect(0, 0, 660, 176);
      roundRect(ctx, 5, 5, 650, 166, 34);
      ctx.fillStyle = palette.labelBg;
      ctx.fill();
      ctx.lineWidth = 3;
      ctx.strokeStyle = hexCss(stage.accent);
      ctx.stroke();

      roundRect(ctx, 22, 30, 116, 116, 30);
      ctx.fillStyle = hexCss(stage.accent);
      ctx.fill();
      ctx.fillStyle = '#ffffff';
      ctx.font = '700 64px "Avenir Next", "Helvetica Neue", system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillText(stage.order, 80, 89);

      ctx.textAlign = 'left';
      ctx.fillStyle = palette.labelInk;
      ctx.font =
        '700 72px "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif';
      ctx.fillText(fitCanvasText(ctx, stage.title, 474), 160, 73);

      ctx.fillStyle = palette.labelMuted;
      ctx.font =
        '600 46px "Avenir Next", "Helvetica Neue", system-ui, sans-serif';
      ctx.fillText(fitCanvasText(ctx, stage.en, 474), 162, 133);
    }
    const texture = new THREE.CanvasTexture(canvas);
    texture.colorSpace = THREE.SRGBColorSpace;
    texture.minFilter = THREE.LinearMipmapLinearFilter;
    texture.magFilter = THREE.LinearFilter;
    texture.generateMipmaps = true;
    texture.anisotropy = Math.min(
      8,
      renderer.capabilities.getMaxAnisotropy?.() ?? 1,
    );
    ownedTextures.push(texture);
    const material = trackMaterial(
      new THREE.SpriteMaterial({
        depthTest: false,
        depthWrite: false,
        map: texture,
        transparent: true,
      }),
    );
    return material;
  }

  function makeNodeLabel(node: ArchNode, accent: number) {
    const isCompact = compact;
    const width = isCompact ? 400 : 560;
    const height = 160;
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (ctx) {
      ctx.clearRect(0, 0, width, height);
      const inset = 5;
      const radius = isCompact ? 24 : 30;
      const border = isCompact ? 3 : 3.5;
      roundRect(ctx, inset, inset, width - inset * 2, height - inset * 2, radius);
      ctx.fillStyle = palette.labelBg;
      ctx.fill();
      ctx.lineWidth = border;
      ctx.strokeStyle = hexCss(mixHex(accent, 0xffffff, themeName === 'light' ? 0.18 : 0.1));
      ctx.stroke();

      // Left accent marker gives each component a strong stage colour cue.
      roundRect(ctx, isCompact ? 20 : 24, 26, isCompact ? 12 : 15, height - 52, 7);
      ctx.fillStyle = hexCss(accent);
      ctx.fill();

      const textX = isCompact ? 48 : 58;
      const maxWidth = width - textX - (isCompact ? 18 : 24);
      const titleSize = isCompact ? 62 : 68;
      const roleSize = isCompact ? 46 : 52;
      ctx.textAlign = 'left';
      ctx.textBaseline = 'middle';
      ctx.fillStyle = palette.labelInk;
      ctx.font = `700 ${titleSize}px "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif`;
      ctx.fillText(fitCanvasText(ctx, node.name, maxWidth), textX, isCompact ? 58 : 60);
      ctx.fillStyle = palette.labelMuted;
      ctx.font = `500 ${roleSize}px "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif`;
      ctx.fillText(
        fitCanvasText(ctx, node.role, maxWidth),
        textX,
        isCompact ? 115 : 120,
      );
    }
    const texture = new THREE.CanvasTexture(canvas);
    texture.colorSpace = THREE.SRGBColorSpace;
    texture.minFilter = THREE.LinearMipmapLinearFilter;
    texture.magFilter = THREE.LinearFilter;
    texture.generateMipmaps = true;
    texture.anisotropy = Math.min(
      8,
      renderer.capabilities.getMaxAnisotropy?.() ?? 1,
    );
    ownedTextures.push(texture);
    return trackMaterial(
      new THREE.SpriteMaterial({
        depthTest: false,
        depthWrite: false,
        map: texture,
        transparent: true,
      }),
    );
  }

  function addIcon(
    parent: any,
    node: ArchNode,
    accentMat: any,
    softMat: any,
    brightMat: any,
  ) {
    const z = 0.27;
    const add = (
      geometry: any,
      material: any,
      x = 0,
      y = 0,
      zz = z,
      rx = 0,
      ry = 0,
      rz = 0,
    ) => {
      const mesh = new THREE.Mesh(trackGeometry(geometry), material);
      mesh.position.set(x, y, zz);
      mesh.rotation.set(rx, ry, rz);
      parent.add(mesh);
      return mesh;
    };

    switch (node.icon) {
      case 'database': {
        for (const [index, y] of [0.15, 0, -0.15].entries()) {
          add(
            new THREE.CylinderGeometry(0.21, 0.21, 0.085, 24),
            index === 0 ? brightMat : accentMat,
            0,
            y,
            z,
          );
        }
        add(new THREE.TorusGeometry(0.22, 0.024, 8, 28), softMat, 0, 0.15, z + 0.01, Math.PI / 2);
        break;
      }
      case 'stream': {
        const heights = [0.22, 0.36, 0.26];
        for (const [index, height] of heights.entries()) {
          add(
            new THREE.BoxGeometry(0.1, height, 0.09),
            index === 1 ? brightMat : accentMat,
            -0.17 + index * 0.17,
            (height - 0.36) / 2,
            z,
          );
        }
        break;
      }
      case 'engine': {
        add(new THREE.TorusGeometry(0.2, 0.055, 10, 32), accentMat, 0, 0, z);
        const core = add(new THREE.IcosahedronGeometry(0.1, 0), brightMat, 0, 0, z + 0.03);
        core.rotation.z = Math.PI / 6;
        break;
      }
      case 'capture': {
        add(new THREE.SphereGeometry(0.095, 16, 12), accentMat, -0.16, 0, z);
        add(new THREE.SphereGeometry(0.095, 16, 12), brightMat, 0.16, 0, z);
        add(new THREE.BoxGeometry(0.2, 0.045, 0.045), softMat, 0, 0, z);
        break;
      }
      case 'format': {
        for (const [index, y] of [0.16, 0, -0.16].entries()) {
          add(
            new THREE.CylinderGeometry(0.215, 0.215, 0.07, 6),
            index === 1 ? brightMat : accentMat,
            0,
            y,
            z,
            Math.PI / 2,
          );
        }
        break;
      }
      case 'layer': {
        const widths = [0.48, 0.36, 0.25];
        for (const [index, w] of widths.entries()) {
          add(
            new THREE.BoxGeometry(w, 0.085, 0.1),
            index === 0 ? brightMat : accentMat,
            0,
            0.17 - index * 0.17,
            z,
          );
        }
        break;
      }
      case 'query': {
        add(new THREE.OctahedronGeometry(0.19, 0), accentMat, 0, 0, z);
        add(new THREE.TorusGeometry(0.27, 0.026, 8, 36), softMat, 0, 0, z, 0.35, 0.25, 0);
        break;
      }
      case 'chart': {
        const heights = [0.2, 0.36, 0.28];
        for (const [index, height] of heights.entries()) {
          add(
            new THREE.BoxGeometry(0.1, height, 0.09),
            index === 1 ? brightMat : accentMat,
            -0.17 + index * 0.17,
            (height - 0.36) / 2,
            z,
          );
        }
        break;
      }
      case 'table': {
        for (let row = 0; row < 2; row += 1) {
          for (let col = 0; col < 2; col += 1) {
            add(
              new THREE.BoxGeometry(0.16, 0.14, 0.09),
              row === 0 && col === 0 ? brightMat : accentMat,
              -0.1 + col * 0.2,
              -0.09 + row * 0.2,
              z,
            );
          }
        }
        break;
      }
    }
  }

  function buildNodeVisual(layout: NodeLayout, stage: ArchStage) {
    const { node } = layout;
    const accent = stage.accent;
    const root = new THREE.Group();
    root.position.set(layout.x, layout.y, layout.z);
    content.add(root);
    const bob = new THREE.Group();
    root.add(bob);

    const materials: NodeMaterialEntry[] = [];
    const accentMats: Array<{ base: number; mat: any }> = [];
    const track = (mat: any, baseOpacity = 1, baseEmissive = 0) => {
      materials.push({ baseEmissive, baseOpacity, mat });
      return mat;
    };

    const bodyColor =
      themeName === 'light'
        ? mixHex(accent, 0xffffff, 0.92)
        : mixHex(accent, palette.nodeBody, 0.82);
    const bodyMat = track(
      trackMaterial(
        new THREE.MeshStandardMaterial({
          color: bodyColor,
          emissive: accent,
          emissiveIntensity: palette.nodeBodyEmissive,
          metalness: 0.16,
          opacity: 1,
          roughness: 0.36,
          transparent: true,
        }),
      ),
      1,
      palette.nodeBodyEmissive,
    );
    const accentMat = track(
      trackMaterial(
        new THREE.MeshStandardMaterial({
          color: accent,
          emissive: accent,
          emissiveIntensity: palette.accentEmissive,
          metalness: 0.24,
          opacity: 1,
          roughness: 0.32,
          transparent: true,
        }),
      ),
      1,
      palette.accentEmissive,
    );
    const brightMat = track(
      trackMaterial(
        new THREE.MeshStandardMaterial({
          color: mixHex(accent, 0xffffff, 0.48),
          emissive: accent,
          emissiveIntensity: palette.accentEmissive * 1.3,
          metalness: 0.1,
          opacity: 1,
          roughness: 0.26,
          transparent: true,
        }),
      ),
      1,
      palette.accentEmissive * 1.3,
    );
    const softMat = track(
      trackMaterial(
        new THREE.MeshStandardMaterial({
          color: mixHex(accent, 0xffffff, 0.68),
          emissive: accent,
          emissiveIntensity: palette.accentEmissive * 0.5,
          metalness: 0.1,
          opacity: 1,
          roughness: 0.5,
          transparent: true,
        }),
      ),
      1,
      palette.accentEmissive * 0.5,
    );
    accentMats.push(
      { base: palette.accentEmissive, mat: accentMat },
      { base: palette.accentEmissive * 1.3, mat: brightMat },
      { base: palette.accentEmissive * 0.5, mat: softMat },
    );

    // Main floating chip.
    const body = new THREE.Mesh(
      roundedShapeGeometry(1.36, 0.86, 0.34, 0.19, 0.04),
      bodyMat,
    );
    bob.add(body);

    const icon = new THREE.Group();
    bob.add(icon);
    addIcon(icon, node, accentMat, softMat, brightMat);

    // Pedestal and hover ring.
    const baseMat = track(
      trackMaterial(
        new THREE.MeshStandardMaterial({
          color: themeName === 'light' ? 0xf8fafc : 0x0f1a2e,
          emissive: accent,
          emissiveIntensity: palette.accentEmissive * 0.35,
          metalness: 0.2,
          opacity: 0.92,
          roughness: 0.55,
          transparent: true,
        }),
      ),
      0.92,
      palette.accentEmissive * 0.35,
    );
    const base = new THREE.Mesh(
      trackGeometry(new THREE.CylinderGeometry(0.46, 0.54, 0.1, 28)),
      baseMat,
    );
    base.position.set(0, -0.47, 0);
    bob.add(base);

    const ringMat = track(
      trackMaterial(
        new THREE.MeshBasicMaterial({
          color: accent,
          depthWrite: false,
          opacity: 0.68,
          transparent: true,
        }),
      ),
      0.68,
    );
    const ring = new THREE.Mesh(
      trackGeometry(new THREE.TorusGeometry(0.58, 0.026, 8, 40)),
      ringMat,
    );
    ring.rotation.x = Math.PI / 2;
    ring.position.y = -0.42;
    bob.add(ring);

    // Orbiting spinner around the component.
    const spinner = new THREE.Group();
    spinner.position.y = 0.02;
    bob.add(spinner);
    const orbitMat = track(
      trackMaterial(
        new THREE.MeshBasicMaterial({
          color: accent,
          depthWrite: false,
          opacity: 0.32,
          transparent: true,
        }),
      ),
      0.32,
    );
    const orbit = new THREE.Mesh(
      trackGeometry(new THREE.TorusGeometry(0.8, 0.018, 6, 48)),
      orbitMat,
    );
    orbit.rotation.x = Math.PI / 2;
    spinner.add(orbit);
    const orbitDotMat = track(
      trackMaterial(
        new THREE.MeshBasicMaterial({
          color: mixHex(accent, 0xffffff, 0.35),
        }),
      ),
      1,
    );
    const orbitDot = new THREE.Mesh(
      trackGeometry(new THREE.SphereGeometry(0.062, 14, 10)),
      orbitDotMat,
    );
    orbitDot.position.set(0.8, 0, 0);
    spinner.add(orbitDot);

    // Soft accent halo behind the component.
    const haloMat = trackMaterial(
      new THREE.SpriteMaterial({
        blending: THREE.NormalBlending,
        color: accent,
        depthTest: false,
        depthWrite: false,
        map: glowTexture,
        opacity: palette.haloOpacity,
        transparent: true,
      }),
    );
    const halo = new THREE.Sprite(haloMat);
    halo.position.set(0, 0.02, -0.25);
    halo.scale.set(2.55, 2.55, 1);
    halo.renderOrder = -1;
    bob.add(halo);

    const labelMat = makeNodeLabel(node, accent);
    const label = new THREE.Sprite(labelMat);
    label.position.set(layout.labelX, layout.labelY, layout.labelZ);
    label.scale.set(layout.labelW, layout.labelH, 1);
    label.renderOrder = 30;
    label.userData.nodeId = node.id;
    content.add(label);
    hitTargets.push(label);

    const hitMat = trackMaterial(
      new THREE.MeshBasicMaterial({
        colorWrite: false,
        depthWrite: false,
        opacity: 0,
        transparent: true,
      }),
    );
    const hit = new THREE.Mesh(
      trackGeometry(new THREE.SphereGeometry(1.04, 10, 8)),
      hitMat,
    );
    hit.position.set(0, -0.12, 0);
    hit.userData.nodeId = node.id;
    root.add(hit);
    hitTargets.push(hit);

    nodeVisuals.set(node.id, {
      accentMats,
      bodyMat,
      bob,
      haloMat,
      haloOpacity: palette.haloOpacity,
      labelMat,
      materials,
      node,
      phase: layout.phase,
      ring,
      root,
      spinner,
    });
  }

  function buildStageVisual(layout: StageLayout) {
    const { stage } = layout;
    const accent = stage.accent;
    const topColor =
      themeName === 'light'
        ? mixHex(accent, 0xffffff, 0.84)
        : mixHex(accent, 0x020617, 0.72);
    const baseColor =
      themeName === 'light'
        ? mixHex(accent, 0xffffff, 0.64)
        : mixHex(accent, 0x020617, 0.84);

    const group = new THREE.Group();
    group.position.set(layout.x, layout.platformY, 0);
    content.add(group);

    // Shadow ellipse under the island.
    const shadowMat = trackMaterial(
      new THREE.MeshBasicMaterial({
        color: 0x000000,
        depthWrite: false,
        map: shadowTexture,
        opacity: palette.shadowOpacity,
        transparent: true,
      }),
    );
    const shadow = new THREE.Mesh(
      trackGeometry(new THREE.PlaneGeometry(layout.width + 1.5, layout.platformDepth + 1.3)),
      shadowMat,
    );
    shadow.rotation.x = -Math.PI / 2;
    shadow.position.y = -0.3;
    shadow.renderOrder = -3;
    group.add(shadow);

    const baseMat = trackMaterial(
      new THREE.MeshStandardMaterial({
        color: baseColor,
        metalness: 0.1,
        opacity: palette.platformOpacity,
        roughness: 0.62,
        transparent: true,
      }),
    );
    const base = new THREE.Mesh(
      roundedShapeGeometry(layout.width, layout.platformDepth, 0.12, 0.38, 0.03),
      baseMat,
    );
    base.rotation.x = Math.PI / 2;
    base.position.y = -0.14;
    group.add(base);

    const topMat = trackMaterial(
      new THREE.MeshStandardMaterial({
        color: topColor,
        emissive: accent,
        emissiveIntensity: themeName === 'light' ? 0.04 : 0.16,
        metalness: 0.12,
        opacity: palette.platformOpacity,
        roughness: 0.5,
        transparent: true,
      }),
    );
    const top = new THREE.Mesh(
      roundedShapeGeometry(layout.width - 0.16, layout.platformDepth - 0.16, 0.17, 0.32, 0.03),
      topMat,
    );
    top.rotation.x = Math.PI / 2;
    top.position.y = 0;
    group.add(top);

    // Accent lip on the front edge makes the five phases easy to scan.
    const lipMat = trackMaterial(
      new THREE.MeshStandardMaterial({
        color: accent,
        emissive: accent,
        emissiveIntensity: themeName === 'light' ? 0.12 : 0.4,
        metalness: 0.18,
        roughness: 0.36,
      }),
    );
    const lip = new THREE.Mesh(
      trackGeometry(new THREE.BoxGeometry(layout.width - 0.72, 0.07, 0.09)),
      lipMat,
    );
    lip.position.set(0, 0.03, layout.platformDepth / 2 - 0.06);
    group.add(lip);

    const headerMat = makeStageLabel(stage);
    const header = new THREE.Sprite(headerMat);
    header.position.set(layout.x, layout.headerY, compact ? 1.35 : 0.1);
    header.scale.set(layout.headerW, layout.headerH, 1);
    header.renderOrder = 29;
    content.add(header);
  }

  function buildLinks() {
    linkVisuals = [];
    const layoutById = new Map(nodeLayouts.map((layout) => [layout.node.id, layout]));
    ARCH_LINKS.forEach((link: ArchLink, linkIndex: number) => {
      const fromLayout = layoutById.get(link.from);
      const toLayout = layoutById.get(link.to);
      if (!fromLayout || !toLayout) return;
      const fromStage = ARCH_STAGES.find((stage) => stage.id === fromLayout.node.stage)!;
      const toStage = ARCH_STAGES.find((stage) => stage.id === toLayout.node.stage)!;
      const accent = toStage.accent;

      const fromVec = new THREE.Vector3(fromLayout.x, fromLayout.y, fromLayout.z);
      const toVec = new THREE.Vector3(toLayout.x, toLayout.y, toLayout.z);
      const delta = toVec.clone().sub(fromVec);
      const distance = delta.length();
      const dir = delta.clone().normalize();
      const start = fromVec.clone().addScaledVector(dir, Math.min(0.76, distance * 0.32));
      const end = toVec.clone().addScaledVector(dir, -Math.min(0.76, distance * 0.32));
      const c1 = start.clone().addScaledVector(end.clone().sub(start), 0.34);
      const c2 = start.clone().addScaledVector(end.clone().sub(start), 0.66);
      // Bow every connection through depth so links read as 3D curves.
      c1.z += 0.5;
      c2.z += 0.5;
      const curve = new THREE.CubicBezierCurve3(start, c1, c2, end);

      const tubeMat = trackMaterial(
        new THREE.MeshBasicMaterial({
          color: accent,
          depthWrite: false,
          opacity: palette.linkOpacity,
          transparent: true,
        }),
      );
      const tube = new THREE.Mesh(
        trackGeometry(new THREE.TubeGeometry(curve, 56, 0.032, 6, false)),
        tubeMat,
      );
      tube.renderOrder = 0;
      content.add(tube);

      const arrowMat = trackMaterial(
        new THREE.MeshBasicMaterial({
          color: mixHex(accent, themeName === 'light' ? 0x000000 : 0xffffff, 0.12),
          depthWrite: false,
          opacity: Math.min(1, palette.linkOpacity + 0.22),
          transparent: true,
        }),
      );
      const arrow = new THREE.Mesh(
        trackGeometry(new THREE.ConeGeometry(0.095, 0.32, 10)),
        arrowMat,
      );
      const arrowT = 0.9;
      arrow.position.copy(curve.getPointAt(arrowT));
      arrow.quaternion.setFromUnitVectors(
        new THREE.Vector3(0, 1, 0),
        curve.getTangentAt(arrowT).normalize(),
      );
      arrow.renderOrder = 2;
      content.add(arrow);

      const packets: PacketVisual[] = [];
      const packetCount = Math.max(2, Math.min(4, Math.round(distance / 2.2) + 1));
      for (let index = 0; index < packetCount; index += 1) {
        const mat = trackMaterial(
          new THREE.SpriteMaterial({
            blending: THREE.NormalBlending,
            color: mixHex(accent, 0xffffff, themeName === 'light' ? 0.18 : 0.45),
            depthTest: false,
            depthWrite: false,
            map: glowTexture,
            opacity: 0.95,
            transparent: true,
          }),
        );
        const sprite = new THREE.Sprite(mat);
        sprite.renderOrder = 12;
        content.add(sprite);
        packets.push({
          mat,
          offset: index / packetCount + ((linkIndex * 0.137) % 1),
          size: index === 0 ? 0.17 : 0.14,
          sprite,
          staticPhase: 0.16 + index * 0.26,
        });
      }

      linkVisuals.push({
        arrowBase: Math.min(1, palette.linkOpacity + 0.22),
        arrowMat,
        baseOpacity: palette.linkOpacity,
        curve,
        dimFactor: 1,
        duration: 2.1 + (linkIndex % 4) * 0.28,
        from: link.from,
        packets,
        to: link.to,
        tubeMat,
      });
      void fromStage;
    });
  }

  function buildBackground() {
    if (compact) return;
    const grid = new THREE.GridHelper(46, 46, palette.ground, palette.ground);
    const gridMaterial = grid.material as any;
    gridMaterial.transparent = true;
    gridMaterial.opacity = palette.groundOpacity;
    gridMaterial.depthWrite = false;
    ownedMaterials.push(gridMaterial);
    ownedGeometries.push(grid.geometry);
    grid.position.set((bounds.minX + bounds.maxX) / 2, -3.32, 0);
    content.add(grid);
  }

  function disposeContent() {
    if (content) {
      scene.remove(content);
      content = undefined;
    }
    for (const geometry of ownedGeometries) geometry.dispose();
    for (const material of ownedMaterials) material.dispose();
    for (const texture of ownedTextures) texture.dispose();
    ownedGeometries = [];
    ownedMaterials = [];
    ownedTextures = [];
    hitTargets = [];
    nodeVisuals.clear();
    linkVisuals = [];
    nodeLayouts = [];
    stageLayouts = [];
  }

  function computeLayout() {
    const nextStages: StageLayout[] = ARCH_STAGES.map((stage) => {
      if (compact) {
        return {
          headerH: COMPACT_HEADER.h,
          headerW: COMPACT_HEADER.w,
          headerY: stage.compact.y + COMPACT_HEADER_OFFSET,
          platformDepth: PLATFORM_DEPTH_COMPACT,
          platformY: stage.compact.platformY,
          stage,
          width: stage.compact.width,
          x: stage.compact.x,
        };
      }
      return {
        headerH: WIDE_HEADER.h,
        headerW: WIDE_HEADER.w,
        headerY: WIDE_HEADER_Y,
        platformDepth: PLATFORM_DEPTH_WIDE,
        platformY: stage.wide.platformY,
        stage,
        width: stage.wide.width,
        x: stage.wide.x,
      };
    });
    const nextNodes: NodeLayout[] = ARCH_NODES.map((node, index) => {
      const point = compact ? node.compact : node.wide;
      const label = compact ? COMPACT_LABEL : WIDE_LABEL;
      return {
        labelH: label.h,
        labelW: label.w,
        labelX: point.x,
        labelY: point.y + label.offsetY,
        labelZ: point.z + 0.32,
        node,
        phase: index * 0.71 + point.x * 0.19,
        x: point.x,
        y: point.y,
        z: point.z,
      };
    });
    stageLayouts = nextStages;
    nodeLayouts = nextNodes;
  }

  function computeBounds() {
    let minX = Infinity;
    let maxX = -Infinity;
    let minY = Infinity;
    let maxY = -Infinity;
    for (const layout of stageLayouts) {
      minX = Math.min(minX, layout.x - layout.width / 2 - 0.35);
      maxX = Math.max(maxX, layout.x + layout.width / 2 + 0.35);
      minY = Math.min(
        minY,
        layout.platformY - 0.34,
        layout.headerY - layout.headerH / 2 - 0.1,
      );
      maxY = Math.max(
        maxY,
        layout.platformY + 0.2,
        layout.headerY + layout.headerH / 2 + 0.12,
      );
    }
    for (const layout of nodeLayouts) {
      minX = Math.min(minX, layout.labelX - layout.labelW / 2 - 0.12);
      maxX = Math.max(maxX, layout.labelX + layout.labelW / 2 + 0.12);
      minY = Math.min(
        minY,
        layout.labelY - layout.labelH / 2 - 0.1,
        layout.y - 0.58,
      );
      maxY = Math.max(
        maxY,
        layout.labelY + layout.labelH / 2 + 0.1,
        layout.y + 0.62,
      );
    }
    bounds = {
      maxX,
      maxY,
      minX,
      minY,
      z: (compact ? PLATFORM_DEPTH_COMPACT : PLATFORM_DEPTH_WIDE) / 2 + 0.45,
    };
  }

  function placeCamera(cameraView: { pitch: number; yaw: number }, target: any, dist: number) {
    const cosPitch = Math.cos(cameraView.pitch);
    const sinPitch = Math.sin(cameraView.pitch);
    const cosYaw = Math.cos(cameraView.yaw);
    const sinYaw = Math.sin(cameraView.yaw);
    camera.position.set(
      target.x + sinYaw * cosPitch * dist,
      target.y + sinPitch * dist,
      target.z + cosYaw * cosPitch * dist,
    );
    camera.lookAt(target);
    camera.updateMatrixWorld();
  }

  function fitCamera() {
    const width = host.clientWidth;
    const height = host.clientHeight;
    if (!width || !height) return;
    camera.aspect = width / height;
    camera.updateProjectionMatrix();
    fitTarget.set(
      (bounds.minX + bounds.maxX) / 2,
      (bounds.minY + bounds.maxY) / 2,
      0,
    );
    const corners: any[] = [];
    for (const x of [bounds.minX - 0.15, bounds.maxX + 0.15]) {
      for (const y of [bounds.minY - 0.15, bounds.maxY + 0.15]) {
        for (const z of [-bounds.z, bounds.z]) corners.push(new THREE.Vector3(x, y, z));
      }
    }
    const marginX = 0.97;
    const marginY = 0.94;
    const worstAt = (dist: number) => {
      placeCamera(homeView, fitTarget, dist);
      let worst = 0;
      for (const corner of corners) {
        const projected = corner.clone().project(camera);
        worst = Math.max(
          worst,
          Math.abs(projected.x) / marginX,
          Math.abs(projected.y) / marginY,
        );
      }
      return worst;
    };
    let low = 0.5;
    let high = 24;
    while (worstAt(high) > 1 && high < 220) high *= 1.6;
    for (let i = 0; i < 34; i += 1) {
      const mid = (low + high) / 2;
      if (worstAt(mid) <= 1) high = mid;
      else low = mid;
    }
    homeDist = high;
    placeCamera(homeView, fitTarget, homeDist * zoom);
  }

  function applyCamera() {
    placeCamera(view, fitTarget, homeDist * zoom);
  }

  function applyFocusVisuals() {
    const focusId = hoveredId ?? selectedId;
    const hasSelection = Boolean(selectedId);
    const connected = focusId ? neighbours.get(focusId) ?? new Set<string>() : new Set<string>();

    for (const visual of nodeVisuals.values()) {
      const isFocus = Boolean(focusId) && focusId === visual.node.id;
      const isNear = isFocus || (Boolean(focusId) && connected.has(visual.node.id));
      let factor = 1;
      if (focusId) {
        if (hasSelection) factor = isFocus ? 1 : isNear ? 0.94 : 0.34;
        else factor = isFocus ? 1 : isNear ? 0.94 : 0.8;
      }
      visual.root.scale.setScalar(isFocus ? 1.075 : 1);
      for (const entry of visual.materials) {
        entry.mat.opacity = Math.min(1, entry.baseOpacity * factor);
      }
      visual.bodyMat.emissiveIntensity = isFocus
        ? palette.nodeBodyEmissive + 0.2
        : palette.nodeBodyEmissive;
      for (const entry of visual.accentMats) {
        entry.mat.emissiveIntensity = isFocus ? entry.base + 0.25 : entry.base;
      }
      visual.haloOpacity = isFocus
        ? Math.min(0.5, palette.haloOpacity + 0.2)
        : palette.haloOpacity * (hasSelection && !isNear ? 0.3 : 1);
      visual.labelMat.opacity = hasSelection && !isNear ? 0.52 : 1;
    }

    for (const visual of linkVisuals) {
      const touches =
        Boolean(focusId) && (visual.from === focusId || visual.to === focusId);
      let dim = 1;
      if (focusId) {
        if (touches) dim = 1;
        else dim = hasSelection ? 0.14 : 0.34;
      }
      visual.dimFactor = dim;
      visual.tubeMat.opacity = Math.min(1, visual.baseOpacity * (touches ? 1.7 : dim));
      visual.arrowMat.opacity = Math.min(1, visual.arrowBase * (touches ? 1.5 : dim));
    }
  }

  function updateScene() {
    const t = elapsed;
    const reduced = motion.matches;
    for (const visual of nodeVisuals.values()) {
      const bobY = reduced ? 0 : Math.sin(t * 0.9 + visual.phase) * 0.045;
      visual.bob.position.y = bobY;
      if (reduced) {
        visual.spinner.rotation.y = 0.55 + visual.phase;
      } else {
        visual.spinner.rotation.y = visual.phase + t * 0.42;
      }
      const pulse =
        !reduced && hoveredId === visual.node.id
          ? 0.9 + 0.1 * Math.sin(t * 3.2)
          : 1;
      visual.haloMat.opacity = Math.min(1, visual.haloOpacity * pulse);
    }
    for (const visual of linkVisuals) {
      for (const packet of visual.packets) {
        const progress = reduced
          ? packet.staticPhase
          : (t / visual.duration + packet.offset) % 1;
        const fade = reduced
          ? 0.86
          : Math.min(1, progress * 10, (1 - progress) * 10);
        const point = visual.curve.getPointAt(progress);
        packet.sprite.position.copy(point);
        packet.sprite.scale.setScalar(
          packet.size * (0.45 + 0.55 * fade) * (reduced ? 0.85 : 1),
        );
        packet.mat.opacity = 0.96 * fade * Math.max(0.12, visual.dimFactor);
      }
    }
  }

  function draw() {
    if (!content) return;
    updateScene();
    renderer.render(scene, camera);
  }

  function rebuild() {
    if (disposed) return;
    disposeContent();
    content = new THREE.Group();
    scene.add(content);
    computeLayout();
    computeBounds();
    buildBackground();
    for (const stage of stageLayouts) buildStageVisual(stage);
    for (const layout of nodeLayouts) {
      const stage = ARCH_STAGES.find((item) => item.id === layout.node.stage)!;
      buildNodeVisual(layout, stage);
    }
    buildLinks();
    fitCamera();
    applyCamera();
    applyFocusVisuals();
    draw();
  }

  function handleResize() {
    if (disposed) return;
    const width = host.clientWidth;
    const height = host.clientHeight;
    if (!width || !height) return;
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(width, height, false);
    const nextCompact = width < COMPACT_WIDTH;
    if (nextCompact !== compact || !content) {
      compact = nextCompact;
      if (compact) {
        view = { ...HOME_COMPACT };
        homeView = { ...HOME_COMPACT };
      } else {
        view = { ...HOME_WIDE };
        homeView = { ...HOME_WIDE };
      }
      zoom = 1;
      rebuild();
      return;
    }
    fitCamera();
    applyCamera();
    draw();
  }

  function stop() {
    if (frame) cancelAnimationFrame(frame);
    frame = 0;
    lastTime = 0;
  }

  function tick(time: number) {
    frame = 0;
    if (disposed) return;
    if (!lastTime) lastTime = time;
    const delta = Math.min(time - lastTime, 50) / 1000;
    lastTime = time;
    if (!motion.matches) elapsed += delta;
    updateScene();
    renderer.render(scene, camera);
    if (!motion.matches && !document.hidden && inView) {
      frame = requestAnimationFrame(tick);
    } else {
      lastTime = 0;
    }
  }

  function syncMotion() {
    if (disposed) return;
    if (motion.matches || document.hidden || !inView) {
      stop();
      draw();
    } else if (!frame) {
      lastTime = 0;
      frame = requestAnimationFrame(tick);
    }
  }

  function pickNode(clientX: number, clientY: number): string | null {
    if (!hitTargets.length) return null;
    const rect = host.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    pointerNdc.set(
      ((clientX - rect.left) / rect.width) * 2 - 1,
      -((clientY - rect.top) / rect.height) * 2 + 1,
    );
    raycaster.setFromCamera(pointerNdc, camera);
    const hits = raycaster.intersectObjects(hitTargets, false);
    for (const hit of hits) {
      const id = hit.object?.userData?.nodeId;
      if (id) return id as string;
    }
    return null;
  }

  function updateHover(nextId: string | null, clientX = 0, clientY = 0) {
    if (nextId === hoveredId) {
      if (nextId) options.onHover?.(nextId, clientX, clientY);
      return;
    }
    hoveredId = nextId;
    host.style.cursor = nextId ? 'pointer' : '';
    options.onHover?.(nextId, clientX, clientY);
    applyFocusVisuals();
    draw();
  }

  function clearHover() {
    if (!hoveredId) return;
    hoveredId = null;
    host.style.cursor = '';
    options.onHover?.(null, 0, 0);
    applyFocusVisuals();
    draw();
  }

  function onPointerDown(event: PointerEvent) {
    if (event.pointerType === 'mouse' && event.button !== 0) return;
    if (event.pointerType === 'touch') {
      touchPointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
      if (touchPointers.size === 2) {
        const [first, second] = [...touchPointers.values()];
        pinchStartDistance = Math.hypot(
          first!.x - second!.x,
          first!.y - second!.y,
        );
        pinchStartZoom = zoom;
        pinchActive = true;
        if (activePointer) {
          activePointer = undefined;
          host.classList.remove('is-dragging');
        }
        updateHover(null);
        return;
      }
    }
    if (activePointer) return;
    activePointer = {
      id: event.pointerId,
      moved: false,
      startX: event.clientX,
      startY: event.clientY,
      x: event.clientX,
      y: event.clientY,
    };
    try {
      host.setPointerCapture(event.pointerId);
    } catch {
      // Ignore unsupported pointer capture.
    }
  }

  function onPointerMove(event: PointerEvent) {
    if (event.pointerType === 'touch') {
      if (touchPointers.has(event.pointerId)) {
        touchPointers.set(event.pointerId, {
          x: event.clientX,
          y: event.clientY,
        });
      }
      if (pinchActive && touchPointers.size >= 2) {
        const [first, second] = [...touchPointers.values()];
        const distance = Math.hypot(
          first!.x - second!.x,
          first!.y - second!.y,
        );
        if (pinchStartDistance > 0 && distance > 0) {
          zoom = clamp(pinchStartZoom * (distance / pinchStartDistance), 0.55, 1.85);
          applyCamera();
          draw();
        }
        return;
      }
    }
    if (activePointer && activePointer.id === event.pointerId) {
      const dx = event.clientX - activePointer.x;
      const dy = event.clientY - activePointer.y;
      if (
        !activePointer.moved &&
        Math.hypot(
          event.clientX - activePointer.startX,
          event.clientY - activePointer.startY,
        ) > 4
      ) {
        activePointer.moved = true;
        host.classList.add('is-dragging');
        clearHover();
      }
      if (activePointer.moved) {
        view.yaw = clamp(view.yaw - dx * 0.0055, -0.72, 0.72);
        view.pitch = clamp(view.pitch + dy * 0.0042, 0.06, 0.78);
        activePointer.x = event.clientX;
        activePointer.y = event.clientY;
        applyCamera();
        draw();
      }
      return;
    }
    if (event.pointerType === 'mouse') {
      updateHover(
        pickNode(event.clientX, event.clientY),
        event.clientX,
        event.clientY,
      );
    }
  }

  function releaseActivePointer(event?: PointerEvent) {
    if (!activePointer) return;
    const id = activePointer.id;
    activePointer = undefined;
    host.classList.remove('is-dragging');
    try {
      if (host.hasPointerCapture(id)) host.releasePointerCapture(id);
    } catch {
      // Ignore.
    }
    if (event) void event;
  }

  function onPointerUp(event: PointerEvent) {
    touchPointers.delete(event.pointerId);
    if (touchPointers.size < 2) pinchActive = false;
    if (!activePointer || activePointer.id !== event.pointerId) {
      if (!activePointer && event.pointerType !== 'mouse') {
        host.style.cursor = '';
      }
      return;
    }
    const wasMoved = activePointer.moved;
    releaseActivePointer(event);
    if (!wasMoved) {
      const nextId = pickNode(event.clientX, event.clientY);
      selectedId = nextId;
      hoveredId = nextId;
      host.style.cursor = nextId ? 'pointer' : '';
      options.onSelect?.(nextId);
      applyFocusVisuals();
      draw();
    }
  }

  function onPointerCancel(event: PointerEvent) {
    touchPointers.delete(event.pointerId);
    if (touchPointers.size < 2) pinchActive = false;
    if (activePointer?.id === event.pointerId) releaseActivePointer(event);
  }

  function onLostCapture(event: PointerEvent) {
    if (activePointer?.id === event.pointerId) releaseActivePointer(event);
  }

  function onPointerLeave() {
    if (activePointer) return;
    host.style.cursor = '';
    clearHover();
  }

  function onWheel(event: WheelEvent) {
    event.preventDefault();
    const delta = event.deltaMode === 1 ? event.deltaY * 18 : event.deltaY;
    zoom = clamp(zoom * Math.exp(delta * 0.0012), 0.55, 1.85);
    applyCamera();
    draw();
  }

  function onContextLost(event: Event) {
    event.preventDefault();
    options.onError?.();
  }

  function applyTheme() {
    const next: 'dark' | 'light' =
      host.dataset.colorScheme === 'dark' ? 'dark' : 'light';
    if (next === themeName) return;
    themeName = next;
    palette = PALETTES[themeName];
    rebuild();
  }

  function resetView() {
    view = { ...homeView };
    zoom = 1;
    applyCamera();
    draw();
  }

  function zoomBy(factor: number) {
    zoom = clamp(zoom * factor, 0.55, 1.85);
    applyCamera();
    draw();
  }

  function setSelected(nodeId?: string | null) {
    selectedId = nodeId && nodeVisuals.has(nodeId) ? nodeId : null;
    if (selectedId && hoveredId && hoveredId !== selectedId) hoveredId = null;
    if (!disposed && content) {
      applyFocusVisuals();
      draw();
    }
  }

  const sizeObserver = new ResizeObserver(() => handleResize());
  const themeObserver = new MutationObserver(() => applyTheme());
  const visibilityObserver = new IntersectionObserver((entries) => {
    const entry = entries[0];
    inView = Boolean(entry?.isIntersecting);
    syncMotion();
  });
  const visibilityChangeHandler = () => syncMotion();

  sizeObserver.observe(host);
  themeObserver.observe(host, { attributeFilter: ['data-color-scheme'] });
  visibilityObserver.observe(host);
  motion.addEventListener('change', syncMotion);
  document.addEventListener('visibilitychange', visibilityChangeHandler);
  host.addEventListener('pointerdown', onPointerDown);
  host.addEventListener('pointermove', onPointerMove);
  host.addEventListener('pointerup', onPointerUp);
  host.addEventListener('pointercancel', onPointerCancel);
  host.addEventListener('lostpointercapture', onLostCapture);
  host.addEventListener('pointerleave', onPointerLeave);
  host.addEventListener('wheel', onWheel, { passive: false });
  renderer.domElement.addEventListener('webglcontextlost', onContextLost);

  function detachListeners() {
    sizeObserver.disconnect();
    themeObserver.disconnect();
    visibilityObserver.disconnect();
    motion.removeEventListener('change', syncMotion);
    document.removeEventListener('visibilitychange', visibilityChangeHandler);
    host.removeEventListener('pointerdown', onPointerDown);
    host.removeEventListener('pointermove', onPointerMove);
    host.removeEventListener('pointerup', onPointerUp);
    host.removeEventListener('pointercancel', onPointerCancel);
    host.removeEventListener('lostpointercapture', onLostCapture);
    host.removeEventListener('pointerleave', onPointerLeave);
    host.removeEventListener('wheel', onWheel);
    renderer.domElement.removeEventListener('webglcontextlost', onContextLost);
  }

  try {
    handleResize();
  } catch (error) {
    detachListeners();
    disposeContent();
    glowTexture.dispose();
    shadowTexture.dispose();
    renderer.dispose();
    renderer.domElement.remove();
    throw error;
  }
  syncMotion();

  return {
    dispose() {
      if (disposed) return;
      disposed = true;
      stop();
      detachListeners();
      host.classList.remove('is-dragging');
      host.style.cursor = '';
      activePointer = undefined;
      touchPointers.clear();
      disposeContent();
      glowTexture.dispose();
      shadowTexture.dispose();
      renderer.dispose();
      try {
        renderer.forceContextLoss();
      } catch {
        // Ignore.
      }
      renderer.domElement.remove();
    },
    resetView,
    setSelected,
    zoomBy,
  };
}
