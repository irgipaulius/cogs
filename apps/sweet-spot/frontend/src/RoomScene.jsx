import { useMemo } from "react";
import { Canvas } from "@react-three/fiber";
import { OrbitControls, Line } from "@react-three/drei";
import * as THREE from "three";
import { pressureAt } from "./acoustics.js";

function RoomWireframe({ L, W, H, mode }) {
  const center = useMemo(() => new THREE.Vector3(L / 2, H / 2, W / 2), [L, W, H]);

  const boxLines = useMemo(() => {
    const x0 = 0;
    const y0 = 0;
    const z0 = 0;
    const x1 = L;
    const y1 = H;
    const z1 = W;
    const corners = [
      [x0, y0, z0],
      [x1, y0, z0],
      [x1, y1, z0],
      [x0, y1, z0],
      [x0, y0, z1],
      [x1, y0, z1],
      [x1, y1, z1],
      [x0, y1, z1],
    ];
    const edges = [
      [0, 1],
      [1, 2],
      [2, 3],
      [3, 0],
      [4, 5],
      [5, 6],
      [6, 7],
      [7, 4],
      [0, 4],
      [1, 5],
      [2, 6],
      [3, 7],
    ];
  return edges.map(([a, b], i) => (
      <Line
        key={i}
        points={[
          corners[a],
          corners[b],
        ]}
        color="#555"
        lineWidth={1}
      />
    ));
  }, [L, W, H]);

  const slice = useMemo(() => {
    if (!mode) return null;
    const res = 32;
    const positions = [];
    const colors = [];
    const y = H / 2;
    for (let iz = 0; iz <= res; iz++) {
      for (let ix = 0; ix <= res; ix++) {
        const x = (ix / res) * L;
        const z = (iz / res) * W;
        const p = pressureAt(x, y, z, mode, L, W, H);
        positions.push(x, y + 0.01, z);
        const c = new THREE.Color().setHSL(0.58 - p * 0.35, 0.7, 0.35 + p * 0.35);
        colors.push(c.r, c.g, c.b);
      }
    }
    const geom = new THREE.BufferGeometry();
    geom.setAttribute("position", new THREE.Float32BufferAttribute(positions, 3));
    geom.setAttribute("color", new THREE.Float32BufferAttribute(colors, 3));
    return geom;
  }, [L, W, H, mode]);

  return (
    <group>
      {boxLines}
      {slice && (
        <points geometry={slice}>
          <pointsMaterial size={6} vertexColors sizeAttenuation={false} />
        </points>
      )}
      <mesh position={[L * 0.92, H * 0.08, 0]}>
        <boxGeometry args={[0.06, 0.06, 0.06]} />
        <meshBasicMaterial color="#c53030" />
      </mesh>
      <mesh position={[0, H * 0.92, 0]}>
        <boxGeometry args={[0.06, 0.06, 0.06]} />
        <meshBasicMaterial color="#2f855a" />
      </mesh>
      <mesh position={[0, 0, W * 0.92]}>
        <boxGeometry args={[0.06, 0.06, 0.06]} />
        <meshBasicMaterial color="#2c5282" />
      </mesh>
    </group>
  );
}

export function RoomScene({ L, W, H, mode }) {
  const dist = Math.max(L, W, H) * 2.2;
  return (
    <div className="h-[280px] w-full rounded-lg border border-stone-200 bg-stone-100">
      <Canvas
        camera={{ position: [dist, dist * 0.85, dist], fov: 45, near: 0.1, far: dist * 4 }}
        onCreated={({ camera }) => camera.lookAt(L / 2, H / 2, W / 2)}
      >
        <ambientLight intensity={0.85} />
        <RoomWireframe L={L} W={W} H={H} mode={mode} />
        <OrbitControls target={[L / 2, H / 2, W / 2]} makeDefault />
      </Canvas>
    </div>
  );
}