import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Self-contained server output for a small Docker runtime image.
  output: "standalone",
  // Pin the workspace root to this app so a stray parent lockfile doesn't
  // confuse Turbopack's root inference.
  turbopack: {
    root: import.meta.dirname,
  },
};

export default nextConfig;
