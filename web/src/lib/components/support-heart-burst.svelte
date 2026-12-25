<script lang="ts">
  import { onMount } from "svelte";
  import { Tween } from "svelte/motion";

  type Props = {
    x: number;
    y: number;
    onfinish: () => void;
  };

  let { x, y, onfinish }: Props = $props();

  const COLORS = [
    "#fb7185",
    "#f472b6",
    "#fbbf24",
    "#34d399",
    "#38bdf8",
    "#a78bfa",
    "#fb923c",
  ];
  const COUNT = 36;
  const DURATION_MS = 1500;
  const GRAVITY = 380;
  const DRAG = 1.5;
  // Lift every particle a little so the burst rises before gravity pulls it down.
  const LAUNCH_LIFT = 170;

  type Particle = {
    id: number;
    vx: number;
    vy: number;
    gravity: number;
    spin: number;
    flipX: number;
    flipY: number;
    color: string;
    width: string;
    height: string;
    radius: string;
  };

  const particles: Particle[] = Array.from({ length: COUNT }, (_, index) => {
    const angle = (index / COUNT) * Math.PI * 2 + (Math.random() - 0.5) * 0.35;
    const speed = 90 + Math.random() * 110;
    const square = index % 4 === 0;
    return {
      id: index,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed - LAUNCH_LIFT,
      gravity: GRAVITY * (0.88 + Math.random() * 0.24),
      spin: (Math.random() - 0.5) * 700,
      flipX: (Math.random() - 0.5) * 900,
      flipY: (Math.random() - 0.5) * 560,
      color: COLORS[Math.floor(Math.random() * COLORS.length)],
      width: square ? "5px" : "4px",
      height: square ? "5px" : `${12 + Math.floor(Math.random() * 3) * 4}px`,
      radius: square ? "1px" : "9999px",
    };
  });

  const progress = new Tween(0, { duration: DURATION_MS });
  let finished = false;

  function finish(): void {
    if (finished) return;
    finished = true;
    onfinish();
  }

  onMount(() => {
    void progress.set(1).then(finish);
  });

  const frames = $derived.by(() => {
    const progressValue = progress.current;
    const seconds = (progressValue * DURATION_MS) / 1000;
    const fadeIn = Math.min(1, progressValue / 0.05);
    const fadeOut =
      progressValue < 0.72 ? 1 : Math.max(0, 1 - (progressValue - 0.72) / 0.28);
    const opacity = fadeIn * fadeOut;
    const scale = Math.min(1, 0.4 + progressValue * 5);
    const decay = Math.exp(-DRAG * seconds);
    const travel = (1 - decay) / DRAG;
    return particles.map((particle) => {
      const dx = particle.vx * travel;
      const terminal = particle.gravity / DRAG;
      const dy = (particle.vy - terminal) * travel + terminal * seconds;
      return {
        ...particle,
        opacity,
        transform: `translate3d(${dx.toFixed(1)}px, ${dy.toFixed(1)}px, 0) rotateZ(${(particle.spin * seconds).toFixed(1)}deg) rotateX(${(particle.flipX * seconds).toFixed(1)}deg) rotateY(${(particle.flipY * seconds).toFixed(1)}deg) scale(${scale.toFixed(2)})`,
      };
    });
  });
</script>

<div class="confetti-layer">
  <div class="confetti-origin" style:left={`${x}px`} style:top={`${y}px`}>
    {#each frames as piece (piece.id)}
      <span
        class="confetti-piece"
        style:width={piece.width}
        style:height={piece.height}
        style:border-radius={piece.radius}
        style:background-color={piece.color}
        style:transform={piece.transform}
        style:opacity={piece.opacity}
      ></span>
    {/each}
  </div>
</div>

<style>
  .confetti-layer {
    position: fixed;
    inset: 0;
    overflow: hidden;
    pointer-events: none;
    z-index: 0;
    contain: layout style paint;
  }

  .confetti-origin {
    position: absolute;
    width: 0;
    height: 0;
  }

  .confetti-piece {
    position: absolute;
    left: 0;
    top: 0;
    translate: -50% -50%;
    pointer-events: none;
    transform-style: preserve-3d;
    will-change: transform, opacity;
  }
</style>
