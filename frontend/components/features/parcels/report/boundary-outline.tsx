import type { MultiPolygon } from '@/lib/types';

const W = 320;
const H = 220;
const PAD = 16;
const M_PER_DEG = 111_320;
const NICE = [10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10_000];

// The boundary as a plain SVG, north up, with a scale bar.
const BoundaryOutline = ({ geometry }: { geometry: MultiPolygon }) => {
  const points = geometry.coordinates.flat(2);
  const lats = points.map(([, lat]) => lat);
  const lat0 = (Math.min(...lats) + Math.max(...lats)) / 2;
  // Squares up degrees of longitude, which shrink away from the equator.
  const kx = Math.cos((lat0 * Math.PI) / 180);

  const xs = points.map(([lon]) => lon * kx);
  const minX = Math.min(...xs);
  const maxY = Math.max(...lats);
  const spanX = Math.max(...xs) - minX || 1e-9;
  const spanY = maxY - Math.min(...lats) || 1e-9;
  const scale = Math.min((W - 2 * PAD) / spanX, (H - 2 * PAD) / spanY);
  const offX = (W - spanX * scale) / 2;
  const offY = (H - spanY * scale) / 2;

  const path = geometry.coordinates
    .flatMap((polygon) =>
      polygon.map(
        (ring) =>
          ring
            .map(([lon, lat], i) => `${i ? 'L' : 'M'}${(offX + (lon * kx - minX) * scale).toFixed(1)},${(offY + (maxY - lat) * scale).toFixed(1)}`)
            .join('') + 'Z',
      ),
    )
    .join('');

  const metresPerPx = M_PER_DEG / scale;
  const barM = [...NICE].reverse().find((m) => m / metresPerPx <= W / 4) ?? NICE[0];
  const barPx = barM / metresPerPx;

  return (
    <svg viewBox={`0 0 ${W} ${H}`} className="w-full max-w-md" role="img" aria-label="Parcel boundary">
      <path d={path} fillRule="evenodd" className="fill-olive/15 stroke-olive" strokeWidth={2} strokeLinejoin="round" />
      <g className="fill-muted-foreground stroke-muted-foreground text-[10px]">
        <path d={`M${W - 14},26 L${W - 14},8 M${W - 18},14 L${W - 14},8 L${W - 10},14`} fill="none" strokeWidth={1.5} />
        <text x={W - 14} y={38} textAnchor="middle" stroke="none">
          N
        </text>
        <path d={`M${PAD},${H - 8} h${barPx}`} strokeWidth={2} />
        <text x={PAD + barPx + 6} y={H - 5} stroke="none">
          {barM >= 1000 ? `${barM / 1000} km` : `${barM} m`}
        </text>
      </g>
    </svg>
  );
};

export default BoundaryOutline;
